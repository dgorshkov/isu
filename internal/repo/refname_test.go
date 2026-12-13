package repo_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/dgorshkov/isu/internal/repo"
)

// A claim is a branch, and a branch has one name however many places git keeps
// it. These are the names the board keys a claim by and prints it as.

func TestBranchNameStripsWhereARefLives(t *testing.T) {
	for ref, want := range map[string]string{
		"refs/heads/isu/ISU-7f3akq":          "isu/ISU-7f3akq",
		"refs/remotes/origin/isu/ISU-7f3akq": "isu/ISU-7f3akq",
		"refs/remotes/fork/feature/retries":  "feature/retries",
		"refs/heads/main":                    "main",
		"HEAD":                               "HEAD",
		"refs/pull/12/merge":                 "refs/pull/12/merge",
		"refs/remotes/origin":                "refs/remotes/origin",
	} {
		require.Equal(t, want, repo.BranchName(ref), ref)
	}
}

func TestShortRefIsWhatGitCallsIt(t *testing.T) {
	for ref, want := range map[string]string{
		"refs/heads/isu/ISU-7f3akq":          "isu/ISU-7f3akq",
		"refs/remotes/origin/isu/ISU-7f3akq": "origin/isu/ISU-7f3akq",
		"HEAD":                               "HEAD",
	} {
		require.Equal(t, want, repo.ShortRef(ref), ref)
	}
}

func TestIsLocalBranchSaysWhereAClaimIsTrue(t *testing.T) {
	require.True(t, repo.IsLocalBranch("refs/heads/isu/ISU-7f3akq"))
	require.False(t, repo.IsLocalBranch("refs/remotes/origin/isu/ISU-7f3akq"))
	require.False(t, repo.IsLocalBranch("HEAD"))

	require.True(t, repo.IsRemoteBranch("refs/remotes/origin/isu/ISU-7f3akq"))
	require.False(t, repo.IsRemoteBranch("refs/heads/isu/ISU-7f3akq"))
	require.False(t, repo.IsRemoteBranch("HEAD"))
}
