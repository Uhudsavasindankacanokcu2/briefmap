---
name: briefmap-trace
description: >
  Localize Go panics, Rust backtraces, Python tracebacks, and Node/TypeScript
  stack traces straight to repo-relative focal functions, direct callers, and
  covering tests within a fixed token budget.
---

# briefmap-trace

Turn a raw stack trace into a minimal debugging slice in one command.

## Usage

```sh
briefmap trace error.log --budget 4000
```

Or pipe directly from a failing test run or clipboard:

```sh
pbpaste | briefmap trace - --budget 4000
```

Start from the top focal frame in the slice, verify the invariant at the failing line, and check the listed callers before patching.
