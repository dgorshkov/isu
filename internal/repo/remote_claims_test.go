package repo_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/dgorshkov/isu/internal/gittest"
	"github.com/dgorshkov/isu/internal/repo"
)

// A claim is a branch pushed to the remote, so it reaches every other clone as a
// remote-tracking ref and as nothing else: there is no local branch until
// somebody makes one. These are the tests for the board reading that ref, and
// for what reading it must not cost.
//
// The remote-tracking refs are written with update-ref rather than a fetch. A
// fetch writes exactly this and nothing else, and a loader test whose subject is
// a ref name has no use for a second repository.

const claimID = "ISU-7f3akq"

// claimed is a repository with one open issue and one claim on it, the claim
// being a local branch isu/ISU-7f3akq. It returns the claim commit.
func claimed(t *testing.T) (*gittest.Repo, string) {
	t.Helper()

	r := gittest.New(t).
		Issue(claimID).Commit("report "+claimID).
		Branch("isu/"+claimID).Checkout("isu/"+claimID).
		As("alice").
		Issue(claimID, gittest.State("resolved")).Commit("claim " + claimID).
		As("").Checkout(gittest.DefaultBranch)

	return r, r.Git("rev-parse", "isu/"+claimID)
}

// track writes a remote-tracking ref the way a fetch does.
func track(r *gittest.Repo, remote, branch, oid string) {
	r.Git("update-ref", "refs/remotes/"+remote+"/"+branch, oid)
}

// The report this story answers: a fresh clone fetched a claim and had no
// branch for it, and the board read nothing.
func TestLoadBoardReadsAClaimThatOnlyExistsAsARemoteTrackingRef(t *testing.T) {
	r, tip := claimed(t)
	track(r, "origin", "isu/"+claimID, tip)
	r.DeleteBranch("isu/" + claimID)

	board, err := open(t, r).LoadBoard(t.Context(), repo.BoardSpec{Trunk: gittest.DefaultBranch})
	require.NoError(t, err)

	require.Equal(t, []string{"refs/remotes/origin/isu/" + claimID}, board.Names())
	require.Equal(t, []string{claimID}, board.Changed["refs/remotes/origin/isu/"+claimID])
}

// What makes reading remote refs affordable is that it is not all of them. The
// board diffs every ref it reads against trunk at about 3.5 ms a ref, which is
// 3.4 s for the 967 remote branches M4-S8 found on react. The claim namespace is
// bounded by live claims and not by branches, so everything outside it is never
// diffed — and the process count, which is what actually prevents the
// regression, says so.
func TestLoadBoardDoesNotReadRemoteBranchesOutsideTheClaimNamespace(t *testing.T) {
	r, tip := claimed(t)
	track(r, "origin", "isu/"+claimID, tip)
	r.DeleteBranch("isu/" + claimID)

	quiet := open(t, r)
	_, err := quiet.LoadBoard(t.Context(), repo.BoardSpec{Trunk: gittest.DefaultBranch})
	require.NoError(t, err)

	before := quiet.Processes()

	// Everything a busy remote has that is not a claim: trunk, its HEAD
	// pointer, a feature branch, a report branch, a branch with a path under
	// isu/ and a claim-shaped name on a remote nested a level deeper.
	for _, branch := range []string{
		gittest.DefaultBranch, "feature/retries", "report/ISU-40b1cc", "isu/a/b", "feature/isu/ISU-7f3akq",
	} {
		track(r, "origin", branch, tip)
	}

	r.Git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/"+gittest.DefaultBranch)

	busy := open(t, r)
	board, err := busy.LoadBoard(t.Context(), repo.BoardSpec{Trunk: gittest.DefaultBranch})
	require.NoError(t, err)

	require.Equal(t, []string{"refs/remotes/origin/isu/" + claimID}, board.Names(),
		"only refs/remotes/*/isu/* is read beside the local branches")

	// before is the process count of the quiet repository, which had the one
	// claim. Five more remote branches and a HEAD pointer cost nothing.
	require.Equal(t, before, busy.Processes(),
		"a remote branch that is not a claim is not diffed against trunk")
}

// Every remote's claims are read, not only origin's: a fork is a remote too.
func TestLoadBoardReadsTheClaimNamespaceOfEveryRemote(t *testing.T) {
	r, tip := claimed(t)
	track(r, "origin", "isu/"+claimID, tip)
	track(r, "fork", "isu/"+claimID, tip)
	r.DeleteBranch("isu/" + claimID)

	board, err := open(t, r).LoadBoard(t.Context(), repo.BoardSpec{Trunk: gittest.DefaultBranch})
	require.NoError(t, err)

	require.Equal(t, []string{
		"refs/remotes/fork/isu/" + claimID,
		"refs/remotes/origin/isu/" + claimID,
	}, board.Names())
}

// The claimant's own clone has the branch and its remote-tracking twin at one
// commit, and they are one branch. Loading both would put somebody's own claim
// on their board twice — and show it under `branches`, count it in `refs`, and
// read every file in it twice for the structural rules.
func TestLoadBoardDoesNotLoadARemoteTwinOfALocalBranch(t *testing.T) {
	r, tip := claimed(t)
	track(r, "origin", "isu/"+claimID, tip)

	loader := open(t, r)
	board, err := loader.LoadBoard(t.Context(), repo.BoardSpec{Trunk: gittest.DefaultBranch})
	require.NoError(t, err)

	require.Equal(t, []string{"refs/heads/isu/" + claimID}, board.Names())

	// One for-each-ref, one ls-tree, one diff-tree for the one ref, one batch.
	require.Equal(t, int64(4), loader.Processes(),
		"the twin is not diffed: it is the same commit")
}

// A twin that is not the same commit is a different claim of the same branch:
// the local one has work the remote has not heard of, or was rebased. Both are
// read, and what makes them one claim is the derivation's business.
func TestLoadBoardLoadsARemoteRefWhoseTipDiffersFromTheLocalBranch(t *testing.T) {
	r, tip := claimed(t)
	track(r, "origin", "isu/"+claimID, tip)

	r.Checkout("isu/"+claimID).File("login.go", "package login\n").Commit("more work").
		Checkout(gittest.DefaultBranch)

	board, err := open(t, r).LoadBoard(t.Context(), repo.BoardSpec{Trunk: gittest.DefaultBranch})
	require.NoError(t, err)

	require.Equal(t, []string{
		"refs/heads/isu/" + claimID,
		"refs/remotes/origin/isu/" + claimID,
	}, board.Names())
}

// Naming a ref explicitly is the caller saying it wants that one, so a twin the
// patterns would have dropped comes back when it is asked for by name.
func TestLoadBoardKeepsATwinThatWasAskedForByName(t *testing.T) {
	r, tip := claimed(t)
	track(r, "origin", "isu/"+claimID, tip)

	board, err := open(t, r).LoadBoard(t.Context(), repo.BoardSpec{
		Trunk: gittest.DefaultBranch, Refs: []string{"refs/remotes/origin/isu/" + claimID},
	})
	require.NoError(t, err)

	require.Equal(t, []string{
		"refs/heads/isu/" + claimID,
		"refs/remotes/origin/isu/" + claimID,
	}, board.Names())
}
