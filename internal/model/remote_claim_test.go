package model_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/dgorshkov/isu/internal/gittest"
	"github.com/dgorshkov/isu/internal/model"
	"github.com/dgorshkov/isu/internal/repo"
)

// M3-S6. A claim is a branch, and one branch can be read from more than one
// place: the claimant's own branch, the remote-tracking ref a fetch wrote for
// it, and the same ref on a second remote. Reading all of them must not make a
// claim into three. A claim is keyed by its issue and its branch name with the
// place stripped, and a different name is a different claim.

const claimedID = "ISU-7f3akq"

// claimedBy is a repository whose issue is claimed on isu/ISU-7f3akq by claimant.
// It returns the claim commit.
func claimedBy(t *testing.T, claimant string) (*gittest.Repo, string) {
	t.Helper()

	r := gittest.New(t).
		Issue(claimedID).Commit("report "+claimedID).
		Branch("isu/"+claimedID).Checkout("isu/"+claimedID).
		As(claimant).Backdate(2).
		Issue(claimedID, gittest.State("resolved")).Commit("claim " + claimedID).
		As("").Backdate(0).Checkout(gittest.DefaultBranch)

	return r, r.Git("rev-parse", "isu/"+claimedID)
}

func fetched(r *gittest.Repo, remote, branch, oid string) {
	r.Git("update-ref", "refs/remotes/"+remote+"/"+branch, oid)
}

// The report: a clone that fetched a claim and has no branch for it.
func TestAClaimOnlyARemoteTrackingRefHoldsIsInProgressAndNamesItsClaimant(t *testing.T) {
	r, tip := claimedBy(t, "alice")
	fetched(r, "origin", "isu/"+claimedID, tip)
	r.DeleteBranch("isu/" + claimedID)

	got := item(t, derive(t, r), claimedID)

	require.Equal(t, model.StatusInProgress, got.Status)
	require.False(t, got.Contended())
	require.Len(t, got.Claims, 1)
	require.Equal(t, "refs/remotes/origin/isu/"+claimedID, got.Claims[0].Ref)
	require.Equal(t, "alice", got.Claims[0].Claimant)
	require.Equal(t, tip, got.Claims[0].Commit)
}

// The claimant's own clone: the branch, and the remote-tracking ref a push left
// beside it. This is the case M4-S8 deferred the whole story on.
func TestAClaimThatIsBothALocalBranchAndItsRemoteTrackingTwinIsOneClaim(t *testing.T) {
	r, tip := claimedBy(t, "alice")
	fetched(r, "origin", "isu/"+claimedID, tip)

	got := item(t, derive(t, r), claimedID)

	require.Len(t, got.Claims, 1)
	require.False(t, got.Contended(), "nobody contends with themselves")
	require.Equal(t, "refs/heads/isu/"+claimedID, got.Claims[0].Ref)
}

// Local ahead of remote, which is a claimant who has worked since they last
// pushed. Same branch, different tips: still one claim, and the local tip wins.
func TestALocalBranchAheadOfItsRemoteTwinIsOneClaimAndTheLocalOneWins(t *testing.T) {
	r, tip := claimedBy(t, "alice")
	fetched(r, "origin", "isu/"+claimedID, tip)

	r.Checkout("isu/"+claimedID).As("alice").
		File("login.go", "package login\n").Commit("retry the login").
		Checkout(gittest.DefaultBranch)

	got := item(t, derive(t, r), claimedID)

	require.Len(t, got.Claims, 1)
	require.False(t, got.Contended())
	require.Equal(t, "refs/heads/isu/"+claimedID, got.Claims[0].Ref)
	require.Equal(t, tip, got.Claims[0].Commit,
		"the claim is still the commit that flipped the state, not the new tip")
}

// A rebase rewrites the claim commit, so the local branch and the remote one no
// longer share a first commit. They are still one branch, which is why the key
// is the name and not the commit.
func TestARebasedLocalBranchIsStillTheSameClaimAsItsRemoteTwin(t *testing.T) {
	r, tip := claimedBy(t, "alice")
	fetched(r, "origin", "isu/"+claimedID, tip)

	r.Checkout("isu/" + claimedID)
	r.Git("commit", "--quiet", "--amend", "--reset-author", "-m", "claim "+claimedID+" again")
	r.Checkout(gittest.DefaultBranch)

	require.NotEqual(t, tip, r.Git("rev-parse", "isu/"+claimedID), "the fixture rewrote the claim")

	got := item(t, derive(t, r), claimedID)

	require.Len(t, got.Claims, 1)
	require.False(t, got.Contended())
	require.Equal(t, "refs/heads/isu/"+claimedID, got.Claims[0].Ref)
}

// One branch on two remotes — a fork the claimant also pushed to — is one claim.
func TestTheSameBranchOnTwoRemotesIsOneClaim(t *testing.T) {
	r, tip := claimedBy(t, "alice")
	fetched(r, "origin", "isu/"+claimedID, tip)
	fetched(r, "fork", "isu/"+claimedID, tip)
	r.DeleteBranch("isu/" + claimedID)

	got := item(t, derive(t, r), claimedID)

	require.Len(t, got.Claims, 1)
	require.Equal(t, "refs/remotes/fork/isu/"+claimedID, got.Claims[0].Ref,
		"with no local branch the first by name speaks for the claim, deterministically")
}

// What contention is for. A second claim on a different branch name is a second
// claim, whether the other branch is local or somebody else's remote one.
func TestAClaimOnAnotherBranchNameIsStillContended(t *testing.T) {
	r, tip := claimedBy(t, "alice")
	fetched(r, "origin", "isu/"+claimedID, tip)
	r.DeleteBranch("isu/" + claimedID)

	r.Branch("isu/"+claimedID+"-again").Checkout("isu/"+claimedID+"-again").
		As("bob").
		Issue(claimedID, gittest.State("resolved")).Commit("claim " + claimedID + " too").
		Checkout(gittest.DefaultBranch)

	got := item(t, derive(t, r), claimedID)

	require.True(t, got.Contended(), "alice on the remote, bob on a local branch")
	require.Len(t, got.Claims, 2)
	require.Equal(t, "refs/heads/isu/"+claimedID+"-again", got.Claims[0].Ref)
	require.Equal(t, "bob", got.Claims[0].Claimant)
	require.Equal(t, "refs/remotes/origin/isu/"+claimedID, got.Claims[1].Ref)
	require.Equal(t, "alice", got.Claims[1].Claimant)
}

func TestTwoClaimsThatAreBothRemoteOnlyAreContended(t *testing.T) {
	r, tip := claimedBy(t, "alice")
	fetched(r, "origin", "isu/"+claimedID, tip)
	r.DeleteBranch("isu/" + claimedID)

	r.Branch("isu/"+claimedID+"-again").Checkout("isu/"+claimedID+"-again").
		As("bob").
		Issue(claimedID, gittest.State("resolved")).Commit("claim " + claimedID + " too").
		Checkout(gittest.DefaultBranch)
	fetched(r, "origin", "isu/"+claimedID+"-again", r.Git("rev-parse", "isu/"+claimedID+"-again"))
	r.DeleteBranch("isu/" + claimedID + "-again")

	got := item(t, derive(t, r), claimedID)

	require.True(t, got.Contended())
	require.Len(t, got.Claims, 2)
}

// A pipeline checks out a merge commit and no branch, and fetches every branch
// beside it — so the pull request under review is HEAD *and* a remote-tracking
// ref, and they are one claim. `isu check` would otherwise warn every claiming
// pull request that it was contended with itself.
func TestAPipelinesHeadBesideItsOwnRemoteBranchIsOneClaim(t *testing.T) {
	r, tip := claimedBy(t, "alice")
	fetched(r, "origin", "isu/"+claimedID, tip)
	r.DeleteBranch("isu/" + claimedID)

	// The merge commit a pull request build checks out: trunk with the branch
	// merged in, detached.
	r.Git("checkout", "--quiet", "--detach", gittest.DefaultBranch)
	r.Git("merge", "--quiet", "--no-ff", "-m", "merge the pull request", tip)

	in := loadWith(t, r, repo.BoardSpec{Trunk: gittest.DefaultBranch, Refs: []string{"HEAD"}})
	got := item(t, model.Derive(in), claimedID)

	require.Contains(t, in.Loaded.Names(), "HEAD")
	require.Contains(t, in.Loaded.Names(), "refs/remotes/origin/isu/"+claimedID)

	require.Len(t, got.Claims, 1, "HEAD is the remote branch, merged")
	require.False(t, got.Contended())
	require.Equal(t, "refs/remotes/origin/isu/"+claimedID, got.Claims[0].Ref,
		"a branch is named in preference to the HEAD that happens to be on it")
}

// ...and that does not make every claim on a ref that is not a branch the same
// claim. A HEAD that is somebody else's work is somebody else's work.
func TestAHeadThatClaimsSomethingElseIsAnotherClaim(t *testing.T) {
	r, tip := claimedBy(t, "alice")
	fetched(r, "origin", "isu/"+claimedID, tip)
	r.DeleteBranch("isu/" + claimedID)

	r.Git("checkout", "--quiet", "--detach", gittest.DefaultBranch)
	r.As("bob").Issue(claimedID, gittest.State("resolved")).Commit("claim " + claimedID + " too")

	in := loadWith(t, r, repo.BoardSpec{Trunk: gittest.DefaultBranch, Refs: []string{"HEAD"}})
	got := item(t, model.Derive(in), claimedID)

	require.True(t, got.Contended())
	require.Len(t, got.Claims, 2)
}

// A HEAD whose claim commit was never looked up cannot be matched by it, and is
// left standing. An unrecognised duplicate is a warning somebody can read; a
// claim wrongly merged into another is one nobody can see.
func TestAHeadWithNoFirstCommitIsNotGuessedToBeAnotherClaim(t *testing.T) {
	r, tip := claimedBy(t, "alice")
	fetched(r, "origin", "isu/"+claimedID, tip)
	r.DeleteBranch("isu/" + claimedID)

	r.Git("checkout", "--quiet", "--detach", gittest.DefaultBranch)
	r.Git("merge", "--quiet", "--no-ff", "-m", "merge the pull request", tip)

	in := loadWith(t, r, repo.BoardSpec{Trunk: gittest.DefaultBranch, Refs: []string{"HEAD"}})
	in.Claims = nil

	got := item(t, model.Derive(in), claimedID)

	require.Len(t, got.Claims, 2)
	require.True(t, got.Contended())
}

// loadWith is load for a test that needs the board spec to say something.
func loadWith(t *testing.T, r *gittest.Repo, spec repo.BoardSpec) model.Input {
	t.Helper()

	loader, err := repo.Open(r.Dir())
	require.NoError(t, err)

	loaded, err := loader.LoadBoard(t.Context(), spec)
	require.NoError(t, err)

	history, err := loader.LoadHistory(t.Context(), spec.Trunk)
	require.NoError(t, err)

	first, err := loader.LoadFirstCommits(t.Context(), spec.Trunk, model.ClaimRefs(loaded))
	require.NoError(t, err)

	return model.Input{
		Loaded: loaded, History: history, Claims: first,
		Config: defaultConfig(), Now: time.Now(),
	}
}
