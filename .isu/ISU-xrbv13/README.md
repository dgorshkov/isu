---
schema: 1
id: ISU-xrbv13
title: M3-S6 · Claims that arrive as remote-tracking refs
type: story
state: resolved
owner: dmitry
created: 2026-12-13
priority: p2
parent: ISU-stb9h3
blocked_by: ISU-fm1qj4
acceptance: a fresh clone with no local branches reads a fetched claim as in progress with its claimant; the claimant's own clone reads one claim and no contention; a claim on another branch name is still contended; the board stays inside the M2-S5 budget.
---
**Done** #24, 2026-12-13. A claim another clone pushed now reads `in progress` with its claimant,
which it did not: the board reads `refs/remotes/*/isu/*` beside `refs/heads/`, and nothing else
under `refs/remotes/`. **The path was chosen by measurement and not by taste.** The board diffs
every ref it reads against trunk, so reading all of `refs/remotes/` costs a process a ref — on
5,000 issues and 967 remote branches that are not claims, **1,170 processes and 7.59 s** against
the six-second budget, and **203 and 1.55 s** for the claim namespace. `make perf` holds that
shape (`TestLoadBoardWithAThousandRemoteBranchesAndTwentyClaimsIsFast`) and asserts the process
count, which is the assertion that prevents the regression: a remote branch that is not a claim
is in no git process at all.
**Self-contention was answered twice, and the second answer is the one that matters.** The loader
does not load a remote-tracking branch that is a local branch at the same commit — the
claimant's own clone, for free, and nothing about their board changes. The derivation keys a
claim by its issue and its branch name with the place taken off, so where the tips differ (worked
since pushing, or rebased) it is still one claim and the local ref speaks for it. **The key is the
name and not the commit on purpose**: a rebase rewrites the claim commit and leaves the branch
the same, so a commit key would have read a rebased claimant as contended with themselves.
**One defect was found that the report did not name.** `isu init --actions` writes
`fetch-depth: 0`, which fetches every branch beside the merge commit a pull request build
checks out, so the pull request under review is `HEAD` *and* `refs/remotes/origin/isu/<ID>`.
Keyed by branch name those are two claims, and every claiming pull request would have been
warned it was contended with itself. A ref that is not a branch has no name to be keyed by, so
that pair — only that pair — is matched by the commit each claimed with; two branches under two
names are never merged that way. This is inferred from what the checkout action documents and
reproduced as the ref layout it describes (`TestAPullRequestIsNotContendedWithItsOwnBranchInAPipeline`),
and was not run on a hosted runner.
**Carve-outs, each a decision for somebody who is not this story.** `isu claim` does not refuse
an issue the board now shows as claimed elsewhere: a remote-tracking ref can be stale, and a
refusal that read one would turn a released claim into a command that will not run. The push
stays the lock and its message stays the answer — the board is now what warns first. Claims
pushed under a name outside `isu/`, remotes whose own name contains a slash, and `report/*`
branches on somebody else's remote are still not read, and `isu check` says the first in so
many words. `isu unclaim` and `g` in the interface still look for a local branch only.
**Corrections.** `repo.DefaultRefPattern` is gone: it named the wrong thing once the default was two
patterns, and `repo.LocalBranches`, `repo.DefaultRefPatterns` and `repo.ShortRef` replace its
three uses. `docs/field-notes.md` keeps M4-S8's finding as it was written and says what this did
about it; the landing page's paragraph saying the warning was not true across a team is rewritten,
because it was exactly what this story made untrue. M3 was reopened to carry this, and its epic
says so. The branch is the one the session was told to use, not the one the working agreement
names.
**Branch** `claude/adoring-cray-1wu9f7`
**Why** A claim is a branch pushed to the remote, so it reaches every other clone as
`refs/remotes/origin/isu/<ID>`, and the board read `refs/heads/` only. `isu board` and
`isu show` therefore said `open` about an issue somebody else had claimed, everywhere except
the claimant's own clone — which is the one place nobody needed telling. M4-S8 measured it and
wrote it down as a limitation (`docs/field-notes.md`), M5-S5 shipped a caveat apologising for
it, and both said it wanted a story of its own. Reported against 0.1.0-dev by a repository
using isu for real: after a fetch, a fresh clone read a pushed claim as `open`; creating the
local branch by hand turned the same commits into `in progress`.
**Build** read `refs/remotes/*/isu/*` as well as `refs/heads/`, and nothing else under
`refs/remotes/`. Two refinements, because the two reasons M4-S8 gave for deferring this are both
real. *Cost:* the board diffs every ref it reads against trunk at 3.5 ms a ref, so reading all of
`refs/remotes/` costs react 3.4 s. The claim namespace is bounded by live claims and not by
branches, so the other 966 are never diffed. *Self-contention:* a claim that is both
`refs/heads/isu/X` and `refs/remotes/origin/isu/X` must not read as two claims. A claim is keyed
by its issue and its branch name with the remote stripped; a remote-tracking ref at the same tip
as its local branch is not loaded at all, and where the tips differ it is one claim and the
local one wins. `isu check`'s claims rule gets the same answer, and the clause saying what it
did not read says what it now does.
**Tests first** a fresh clone with no local branch reads a fetched claim as `in progress`, with
its claimant; the claimant's own clone has one claim and is not contended; a second claim under
another branch name still is; a remote ref outside `isu/` is neither read nor diffed, and the
process count says so; a pipeline's detached HEAD beside the remote branch it came from is one
claim and not two.
**Done when** the acceptance holds, `make all` passes and the board's budget is untouched.
