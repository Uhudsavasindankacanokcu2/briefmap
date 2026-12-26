---
name: briefmap
description: >
  Pull a token-budgeted call-graph context slice (focal code, direct callers and
  callees, and covering tests) before reading whole files. Use when starting a
  task in an unfamiliar codebase, investigating a symbol or bug, or reducing
  context token burn.
---

# briefmap

Pull only the code and call edges needed for the current task instead of reading whole files.

## Commands

1. **Repository skeleton (cold start):**
   ```sh
   briefmap map --budget 2000
   ```
2. **Surgical context slice for a symbol, query, or `file:line` anchor:**
   ```sh
   briefmap slice "<symbol or query>" --budget 4000
   ```
   Use `--format xml` or `--format json` when feeding structured output into downstream tools.
3. **Measure real token savings on the current repo:**
   ```sh
   briefmap bench --budget 4000
   ```

## Fallback

If `briefmap` is not on `PATH`, install it with `brew install Uhudsavasindankacanokcu2/tap/briefmap` or `go install github.com/Uhudsavasindankacanokcu2/briefmap/cmd/briefmap@latest`, or read only the target symbol span and grep direct callers manually.
