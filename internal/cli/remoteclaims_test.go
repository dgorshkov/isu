package cli

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/dgorshkov/isu/internal/gittest"
)

// M3-S6. A claim is a branch pushed to the remote, and the only way another
// clone ever hears of it is as a remote-tracking ref. The board used to read
// refs/heads/ and nothing else, so it said `open` about an issue somebody had
// claimed — in every clone except the claimant's own.
//
// These tests use two real clones of one remote and the real `isu claim`, which
// is the report's own reproduction. Nothing here writes a ref by hand.

// claimedByAlice is alice's clone, with ISU-openly claimed from it, and the
// remote she pushed the claim to.
func claimedByAlice(t *testing.T) *gittest.Repo {
	t.Helper()

	r := claimable(t)
	as(r, "alice")

	isu(t, r.Dir(), "claim", "ISU-openly").ok(t)

	return r
}

// showClaims is what `isu show` says about ISU-openly in a clone.
func showClaims(t *testing.T, dir string) Issue {
	t.Helper()

	return decode[ShowPayload](t, isu(t, dir, "--json", "show", "ISU-openly").ok(t)).Issue
}

func TestAFreshCloneReadsAClaimItNeverMadeABranchFor(t *testing.T) {
	t.Parallel()

	bob := clone(t, claimedByAlice(t))

	require.NotContains(t, branches(t, bob.Dir()), "isu/ISU-openly",
		"the fixture is the report's: the claim exists here only as origin/isu/ISU-openly")

	got := showClaims(t, bob.Dir())

	require.Equal(t, "in progress", got.Status)
	require.False(t, got.Contended)
	require.Len(t, got.Claims, 1)
	require.Equal(t, "refs/remotes/origin/isu/ISU-openly", got.Claims[0].Ref)
	require.Equal(t, "alice", got.Claims[0].Claimant)
}

func TestTheBoardSaysWhoHasAnIssueThatSomebodyElseClaimed(t *testing.T) {
	t.Parallel()

	bob := clone(t, claimedByAlice(t))

	out := isu(t, bob.Dir(), "board").ok(t).stdout

	require.Contains(t, out, "in progress (1)")
	require.Contains(t, out, "claimed by alice")
}

// The claimant's own clone has the branch and the remote-tracking ref the push
// left beside it, and neither the status nor the contention nor the list of
// branches may change for having both.
func TestTheClaimantsOwnCloneReadsOneClaimAndNoContention(t *testing.T) {
	t.Parallel()

	alice := claimedByAlice(t)

	require.NotEmpty(t, alice.Git("rev-parse", "refs/remotes/origin/isu/ISU-openly"),
		"the push left a remote-tracking twin, which is what this is about")

	got := showClaims(t, alice.Dir())

	require.Equal(t, "in progress", got.Status)
	require.False(t, got.Contended)
	require.Len(t, got.Claims, 1)
	require.Equal(t, "refs/heads/isu/ISU-openly", got.Claims[0].Ref)
	require.Equal(t, []string{"refs/heads/isu/ISU-openly"}, got.Elsewhere,
		"one branch is one branch, however many places git keeps a name for it")

	board := decode[BoardPayload](t, isu(t, alice.Dir(), "--json", "board").ok(t))
	require.Equal(t, []string{"refs/heads/isu/ISU-openly"}, board.Refs)
}

// Local ahead of remote is a claimant who has worked since they pushed.
func TestAClaimantWhoHasWorkedSincePushingIsStillOneClaim(t *testing.T) {
	t.Parallel()

	alice := claimedByAlice(t)

	alice.Checkout("isu/ISU-openly").
		File("login.go", "package login\n").Commit("retry the login").
		Checkout(gittest.DefaultBranch)

	got := showClaims(t, alice.Dir())

	require.Len(t, got.Claims, 1)
	require.False(t, got.Contended)
	require.Equal(t, "refs/heads/isu/ISU-openly", got.Claims[0].Ref)
}

// What contention is for, from a clone that has only heard of one of them.
func TestAClaimOnAnotherBranchNameIsContendedWithTheOneThatWasFetched(t *testing.T) {
	t.Parallel()

	carol := clone(t, claimedByAlice(t))

	carol.Branch("fix/openly").Checkout("fix/openly").
		As("carol").
		Issue("ISU-openly", gittest.Owner("dmitry"), gittest.Type("chore"),
			gittest.Title("Something to claim"), gittest.State("resolved")).
		Commit("fix it my way").
		As("").Checkout(gittest.DefaultBranch)

	got := showClaims(t, carol.Dir())

	require.True(t, got.Contended)
	require.Len(t, got.Claims, 2)
	require.Equal(t, "refs/heads/fix/openly", got.Claims[0].Ref)
	require.Equal(t, "carol", got.Claims[0].Claimant)
	require.Equal(t, "refs/remotes/origin/isu/ISU-openly", got.Claims[1].Ref)
	require.Equal(t, "alice", got.Claims[1].Claimant)
}

// `isu check` answers the same question and has to give the same answer. Two
// claims, one of them a branch carol has and the other one she has only
// fetched, is a warning that names both and says which refs it read.
func TestTheClaimRuleSeesAClaimThatOnlyExistsAsARemoteTrackingRef(t *testing.T) {
	t.Parallel()

	carol := clone(t, claimedByAlice(t))

	carol.Branch("isu/ISU-openly-again").Checkout("isu/ISU-openly-again").
		As("carol").
		Issue("ISU-openly", gittest.Owner("dmitry"), gittest.Type("chore"),
			gittest.Title("Something to claim"), gittest.State("resolved")).
		Commit("claim it too").
		As("").Checkout(gittest.DefaultBranch)

	found := only(t, rules(t, carol))

	require.Equal(t, "claims", found.Check)
	require.Equal(t, "warn", found.Severity)
	require.Equal(t, "ISU-openly", found.ID)
	require.Contains(t, found.Message, "claimed on 2 branches at once")
	require.Contains(t, found.Message, "isu/ISU-openly-again (carol)")
	require.Contains(t, found.Message, "origin/isu/ISU-openly (alice)",
		"a remote-tracking ref is named as git names it, with its remote")
}

// The caveat used to say isu read refs/heads/ and so a claim somebody else
// pushed was not in the answer. That stopped being true, and a warning that
// apologises for a limitation that is gone teaches people to ignore it.
func TestTheCaveatSaysWhatIsReadNowAndWhatStillIsNot(t *testing.T) {
	t.Parallel()

	carol := clone(t, claimedByAlice(t))

	carol.Branch("isu/ISU-openly-again").Checkout("isu/ISU-openly-again").
		As("carol").
		Issue("ISU-openly", gittest.Owner("dmitry"), gittest.Type("chore"),
			gittest.Title("Something to claim"), gittest.State("resolved")).
		Commit("claim it too").
		As("").Checkout(gittest.DefaultBranch)

	message := only(t, rules(t, carol)).Message

	require.Contains(t, message, "refs/heads/")
	require.Contains(t, message, "refs/remotes/*/isu/*")
	require.NotContains(t, message, "somebody else pushed and never merged is not in this answer",
		"the sentence that was true before this story and is not now")
	require.Contains(t, message, "any other name")
}

func TestAStaleClaimThatOnlyExistsRemotelyIsReportedAsStale(t *testing.T) {
	t.Parallel()

	r := claiming(t, "isu/ISU-7f3akq", "alice", 30)
	r.WithRemote().Git("push", "--quiet", "origin", "isu/ISU-7f3akq")

	bob := clone(t, r)
	require.NotContains(t, branches(t, bob.Dir()), "isu/ISU-7f3akq")

	found := only(t, rules(t, bob))

	require.Equal(t, "claims", found.Check)
	require.Contains(t, found.Message, "claimed 30 days ago on origin/isu/ISU-7f3akq by alice")
}

// A pipeline checks out a merge commit and no branch and fetches every branch,
// so the pull request under review is HEAD and also origin/isu/<ID>. It is one
// claim, and a warning that told every claiming pull request it was contended
// with itself would be a rule nobody could leave switched on.
func TestAPullRequestIsNotContendedWithItsOwnBranchInAPipeline(t *testing.T) {
	t.Parallel()

	bob := clone(t, claimedByAlice(t))

	bob.Git("checkout", "--quiet", "--detach", gittest.DefaultBranch)
	bob.Git("merge", "--quiet", "--no-ff", "-m", "merge the pull request", "origin/isu/ISU-openly")

	payload := rules(t, bob, "--scope", "tree")

	require.Empty(t, payload.Findings,
		"HEAD is the remote branch merged, and the claims rule has nothing to say about one claim")
}
