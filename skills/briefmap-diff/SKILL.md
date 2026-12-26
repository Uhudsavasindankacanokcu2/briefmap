---
name: briefmap-diff
description: >
  Build a token-budgeted code-review context slice from uncommitted changes,
  staged diffs, or a git branch range combining diff hunks, enclosing focal
  functions, 1-hop caller/callee signatures, uncovered-branch alerts, and test
  commands.
---

# briefmap-diff

Review a change with its surrounding call graph in one packet instead of reading raw hunks in isolation.

## Usage

```sh
# Working tree changes
briefmap diff --budget 4000

# Staged changes before committing
briefmap diff --staged --budget 4000

# PR branch range
briefmap diff main..HEAD --budget 5000
```

Inspect every 1-hop caller signature and any `Uncovered Complex Changes` item before approving or committing.
