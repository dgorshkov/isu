---
schema: 1
id: ISU-81nkx5
title: M8-S4 · Store issues in .isu/
type: story
state: open
owner: dmitry
created: 2026-12-07
priority: p2
parent: ISU-dj6g6k
blocked_by: ISU-evfd4s
acceptance: isu reads and writes issues under .isu/, this repository is migrated, and history from before the move still reads
---
**Branch** `isu/M8-S4-store-issues-in-dot-isu`
**Build** move the issue directory from `issues/` to `.isu/` at the repository root, migrate this
repository, and update the docs and the site to match. `issues/` is no longer read for issues.
**History** `LoadHistory` still walks `issues/` beside `.isu/`, so moving a folder does not
erase when an issue was resolved or whether it was reopened.
**Tests first** an issue under `.isu/` is read and written; a history that crosses the move
reads as one sequence.
**Done when** `make all` passes over the migrated tree.
