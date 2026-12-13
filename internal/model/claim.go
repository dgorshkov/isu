package model

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/dgorshkov/isu/internal/issue"
	"github.com/dgorshkov/isu/internal/repo"
)

// Claim is one branch claiming one issue.
//
// `isu claim` creates branch isu/<ID>, writes `state: resolved` into the issue
// and pushes — before any work starts, so that the loser of a race wastes
// nothing. The push is the compare-and-swap and the state flip is what makes it
// one: two claimants produce two different commits, so the second push is not a
// fast-forward and git rejects it.
//
// Which means a claim is not advisory metadata to reconcile against the
// branches. It is what the branch says, read the same way as everything else.
type Claim struct {
	// Ref is the full name of the claiming branch: refs/heads/isu/<ID> in the
	// clone that made it, refs/remotes/<remote>/isu/<ID> in one that has only
	// fetched it. Where both exist this is the local one — see settle.
	Ref string
	// Claimant is the author of the commit that flipped the state, and empty
	// when that commit was not looked up. A claim with no claimant is still a
	// claim: what the file says is the claim, and this only names who made it.
	Claimant string
	// Email is that author's address.
	Email string
	// Commit is the commit that flipped the state — the first commit on the
	// branch, never its tip.
	Commit string
	// When is that commit's author date, which is when the claim was made.
	When time.Time
	// Age is how long ago that was, and is zero when the claim time is unknown.
	Age time.Duration
	// Stale says the claim is older than stale_days. Somebody said they were
	// doing this and then went quiet, which is the thing a board full of
	// abandoned claims stops being able to tell you.
	Stale bool
}

// Contended reports whether more than one branch is claiming this issue. A
// branch is one claim however many refs git keeps for it — see settle. Two
// people about to do the same work is what a board exists to prevent, so it has
// a name rather than a length comparison at every call site.
func (i *Item) Contended() bool { return len(i.Claims) > 1 }

// Stale reports whether any claim on this issue has gone quiet.
func (i *Item) Stale() bool {
	for _, claim := range i.Claims {
		if claim.Stale {
			return true
		}
	}

	return false
}

// ClaimRefs lists the refs claiming something, which are the refs a caller has
// to look up first commits for before deriving.
//
// It is a pure question about what is already loaded, so it is answered here;
// the lookup it feeds costs a git process per ref, so that belongs to the
// loader. Splitting them is what keeps the process count to the branches that
// actually claim rather than every branch in the repository.
func ClaimRefs(loaded *repo.Board) []string {
	var refs []string

	for _, ref := range loaded.Names() {
		for _, id := range loaded.Changed[ref] {
			if claims(loaded, ref, id) {
				refs = append(refs, ref)

				break
			}
		}
	}

	return refs
}

// claims reports whether a ref claims an issue, as the loaded board has them.
//
// It is the only place that question is asked. Deriving asks it while building
// the board and ClaimRefs asks it before the board exists, and the two walks
// are not the same walk — one is also assembling items — so what they share is
// the rule and nothing else. Written twice, narrowing one of them would hand
// repo.LoadFirstCommits a different set of refs from the one derivation is
// about to annotate, and the claim would come back with no claimant while the
// issue still read `in progress`: a disagreement that shows up as an
// annotation quietly going missing.
func claims(loaded *repo.Board, ref, id string) bool {
	onBranch, carried := loaded.Refs[ref].Get(id)
	if !carried {
		return false
	}

	atTrunk, onTrunk := loaded.Trunk.Get(id)

	return onTrunk && claimed(atTrunk, onBranch)
}

// claim is one ref's claim, annotated with whoever made it.
func (d *deriver) claim(ref string) Claim {
	claim := Claim{Ref: ref}

	first, known := d.in.Claims[ref]
	if !known {
		return claim
	}

	claim.Claimant = first.Author.Name
	claim.Email = first.Author.Email
	claim.Commit = first.OID
	claim.When = first.Author.When
	claim.Age = d.now.Sub(claim.When)
	claim.Stale = claim.Age > d.in.Config.StaleAfter()

	return claim
}

// claimed reports whether a branch's copy of an issue claims it: `state:
// resolved` where trunk says open.
//
// A branch that exists without that flip is deliberately not a claim. It is
// somebody's work on a branch, and until they say so by claiming, the board
// does not speak for them — which is also what makes `isu unclaim` mean
// something, since it flips the state back and leaves the branch standing.
func claimed(atTrunk, onBranch *issue.Issue) bool {
	return atTrunk.State == issue.StateOpen && onBranch.State == issue.StateResolved
}

// settle reduces the refs claiming one issue to the claims there are.
//
// A claim is a branch, and a branch is more than one ref as soon as it has been
// pushed: refs/heads/isu/X in the clone that made it, refs/remotes/origin/isu/X
// in every clone that has fetched it, and the same again for every remote that
// holds it. Reading remote-tracking refs is what lets a clone see a claim it did
// not make, and it would have made every claimant contended with themselves —
// M4-S8's reason for not reading them. So a claim is keyed by its issue and its
// branch name with the place taken off, and refs sharing a key are one claim.
//
// Where they do, one speaks for the claim: a local branch over a remote-tracking
// one, because it is the claimant's own word and the other is what they last
// pushed, and a remote-tracking ref over anything that is not a branch. Within a
// rank the first by ref name does, so that two runs over one repository say the
// same thing. The claim is the commit that flipped the state either way, so
// which ref speaks changes what the claim is *called*, and not who made it or
// when — unless the claimant rebased, in which case the local branch is the
// newer account of the same work.
//
// A branch's name is not the only thing that makes two refs one claim, because a
// ref need not be a branch. A pipeline checks out a merge commit and no branch,
// and fetches the rest: the pull request under review is HEAD *and* a
// remote-tracking ref, and a rule warning every claiming pull request that it
// was contended with itself would be one nobody could leave switched on. A ref
// that is not a branch has no name to be matched by, so it is matched by what it
// claimed with. That is deliberately not how two *branches* are told apart: a
// rebase rewrites the claim commit and leaves the branch the same, so for
// branches the name is the identity and the commit is not.
//
// The result is in ref-name order, which is how Item.Claims is documented.
func settle(claims []Claim) []Claim {
	if len(claims) < 2 {
		return claims
	}

	preferred := slices.Clone(claims)
	slices.SortStableFunc(preferred, func(a, b Claim) int {
		return cmp.Compare(rank(a.Ref), rank(b.Ref))
	})

	var kept []Claim

	for _, claim := range preferred {
		if !slices.ContainsFunc(kept, func(k Claim) bool { return sameClaim(k, claim) }) {
			kept = append(kept, claim)
		}
	}

	slices.SortFunc(kept, func(a, b Claim) int { return strings.Compare(a.Ref, b.Ref) })

	return kept
}

// rank is how much a ref's word is worth when several of them are one claim.
func rank(ref string) int {
	switch {
	case repo.IsLocalBranch(ref):
		return 0
	case repo.IsRemoteBranch(ref):
		return 1
	default:
		return 2
	}
}

// sameClaim reports whether two refs are one claim of one issue.
func sameClaim(a, b Claim) bool {
	if repo.BranchName(a.Ref) == repo.BranchName(b.Ref) {
		return true
	}

	// Two branches under two names are two claims whatever they claimed with.
	if isBranch(a.Ref) && isBranch(b.Ref) {
		return false
	}

	// A claim whose first commit was never looked up cannot be matched by it,
	// and is left standing: an unrecognised duplicate is a warning somebody can
	// read, and a claim wrongly merged is a claim nobody can see.
	return a.Commit != "" && a.Commit == b.Commit
}

func isBranch(ref string) bool { return repo.IsLocalBranch(ref) || repo.IsRemoteBranch(ref) }
