# briefmap agent workflow

Before opening multiple whole files to understand a task, pull a token-budgeted call-graph slice first:

1. **Cold start on an unfamiliar repo:** run `briefmap map --budget 2000` (or MCP tool `briefmap_map`) to see the load-bearing symbols in one shot.
2. **Scoped implementation or bug fix:** run `briefmap slice "<symbol or query>" --budget 4000` (or `briefmap_slice`) to inspect the focal functions, their direct callers/callees, and covering tests.
3. **Stack trace debugging:** pipe the panic or traceback into `briefmap trace -` (or `briefmap_trace`) to jump directly to the implicated repo frames.
4. **Before finishing a diff:** run `briefmap impact --staged --fail-on-uncovered` (or `briefmap impact`) to verify every affected caller and run the exact covering tests.

If the `briefmap` binary is not installed yet, fall back to reading only the exact symbol span and grepping direct callers before editing.
