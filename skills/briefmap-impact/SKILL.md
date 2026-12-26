---
name: briefmap-impact
description: >
  Compute reverse-call blast radius, affected transitive callers, covering tests,
  and uncovered high-branch changes for uncommitted edits, staged diffs, a git
  range, or a specific symbol before opening a PR.
---

# briefmap-impact

Check what your change can break before committing or opening a PR.

## Usage

- Uncommitted working-tree changes:
  ```sh
  briefmap impact
  ```
- Staged diff with CI-style failure when complex modified logic has zero covering test:
  ```sh
  briefmap impact --staged --fail-on-uncovered
  ```
- Branch range or specific symbol:
  ```sh
  briefmap impact main..HEAD --depth 3
  briefmap impact --symbol ValidateJWT --depth 2
  ```

Always inspect every reported caller and run the printed verification commands.
