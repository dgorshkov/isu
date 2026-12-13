package repo

import (
	"strings"

	"github.com/dgorshkov/isu/internal/gitx"
)

// Where a branch can be found.
//
// A claim is a branch pushed to the remote, so the same claim is a different
// ref in every clone that has heard of it: refs/heads/isu/<ID> in the clone
// that made it, and refs/remotes/<remote>/isu/<ID> in every other. The board
// reads both, and these are the names it needs to tell them apart.
const (
	// LocalBranches is where a branch lives in the clone that made it.
	LocalBranches = "refs/heads/"
	// RemoteBranches is where a fetch writes what it found, as
	// refs/remotes/<remote>/<branch>.
	RemoteBranches = "refs/remotes/"
	// ClaimBranchPrefix is the namespace `isu claim` creates its branch in.
	ClaimBranchPrefix = "isu/"

	// RemoteClaims is the one part of the remote-tracking refs the board reads:
	// the claim namespace, on every remote.
	//
	// Not all of refs/remotes/. The board diffs every ref it reads against
	// trunk, which costs about 3.5 ms a ref, so reading every remote branch
	// would bill a repository for its branches — 3.4 s on the 967 that
	// facebook/react carries — where this bills it for its live claims. The
	// pattern is git's own: its `*` does not cross a slash, so this matches
	// refs/remotes/origin/isu/<ID> and not refs/remotes/origin/feature/isu/<ID>
	// or refs/remotes/origin/isu/<a>/<b>, and a remote whose own name contains a
	// slash is not read.
	RemoteClaims = RemoteBranches + "*/" + ClaimBranchPrefix + "*"
)

// DefaultRefPatterns is what the board reads beside trunk: every local branch,
// and every claim a fetch has brought in from a remote.
//
// It is a function rather than a variable so that no caller can edit the
// default for every other.
func DefaultRefPatterns() []string {
	return []string{LocalBranches, RemoteClaims}
}

// IsLocalBranch reports whether a ref is a branch in this clone.
func IsLocalBranch(ref string) bool { return strings.HasPrefix(ref, LocalBranches) }

// IsRemoteBranch reports whether a ref is a remote-tracking branch, which needs
// a remote and a branch both: refs/remotes/origin on its own is a ref that
// names a remote and nothing on it.
func IsRemoteBranch(ref string) bool {
	_, _, ok := remoteBranch(ref)

	return ok
}

// remoteBranch splits refs/remotes/<remote>/<branch>. A remote's name is one
// path segment, which is what git's own default refspec assumes.
func remoteBranch(ref string) (remote, branch string, ok bool) {
	rest, ok := strings.CutPrefix(ref, RemoteBranches)
	if !ok {
		return "", "", false
	}

	remote, branch, ok = strings.Cut(rest, "/")
	if !ok || remote == "" || branch == "" {
		return "", "", false
	}

	return remote, branch, true
}

// BranchName is a ref's branch with where it lives taken off: refs/heads/isu/X
// and refs/remotes/origin/isu/X are both isu/X, which is what makes them one
// claim. A ref that is not a branch — HEAD, a pull request's merge ref — is its
// own name, so that it can never be mistaken for one.
func BranchName(ref string) string {
	if branch, ok := strings.CutPrefix(ref, LocalBranches); ok {
		return branch
	}

	if _, branch, ok := remoteBranch(ref); ok {
		return branch
	}

	return ref
}

// ShortRef is a ref as a person writes it, and as git does: isu/X for a local
// branch, origin/isu/X for a remote-tracking one.
func ShortRef(ref string) string {
	if branch, ok := strings.CutPrefix(ref, LocalBranches); ok {
		return branch
	}

	if IsRemoteBranch(ref) {
		return strings.TrimPrefix(ref, RemoteBranches)
	}

	return ref
}

// withoutTwins drops each remote-tracking branch that is a local branch of the
// same name at the same commit.
//
// It is the claimant's own clone: the branch they made, and the ref their push
// left beside it. They are one branch, and loading both would put somebody's own
// claim on their board twice — under `branches`, in the list of refs, and
// diffed and decoded a second time for nothing. A twin that is not at the same
// commit is not dropped, because it says something the local branch does not
// (the claimant has worked since they pushed, or has rebased), and whether the
// two are one claim is the derivation's question rather than the loader's.
func withoutTwins(refs []gitx.Ref) []gitx.Ref {
	local := map[string]string{}

	for _, ref := range refs {
		if IsLocalBranch(ref.Name) {
			local[BranchName(ref.Name)] = ref.OID
		}
	}

	kept := make([]gitx.Ref, 0, len(refs))

	for _, ref := range refs {
		if oid, twin := local[BranchName(ref.Name)]; twin && IsRemoteBranch(ref.Name) && oid == ref.OID {
			continue
		}

		kept = append(kept, ref)
	}

	return kept
}
