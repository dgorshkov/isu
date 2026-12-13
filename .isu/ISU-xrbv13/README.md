---
schema: 1
id: ISU-xrbv13
title: M3-S6 · Claims that arrive as remote-tracking refs
type: story
state: open
owner: dmitry
created: 2026-12-13
priority: p2
parent: ISU-stb9h3
blocked_by: ISU-fm1qj4
acceptance: a fresh clone with no local branches reads a fetched claim as in progress with its claimant; the claimant's own clone reads one claim and no contention; a claim on another branch name is still contended; the board stays inside the M2-S5 budget.
---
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
