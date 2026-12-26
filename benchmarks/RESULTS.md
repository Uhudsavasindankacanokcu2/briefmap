# Empirical Benchmark Results

Measured with `briefmap v1.1.0` (`briefmap bench --budget 4000 --max-cases 25 <repo>`) on Apple Silicon (macOS arm64, Go 1.24, zero external dependencies).

## Methodology

For each repository, `briefmap bench` measures:

- **Cold index (ms):** full repository walk and AST/structural parse (`--no-cache`).
- **Warm index (ms):** reload using the incremental file-mtime/size cache stored outside the git worktree (`os.UserCacheDir()/briefmap/`).
- **Full touched files (baseline):** total estimated tokens of reading the file containing the focal symbol plus every file containing its direct 1-hop callers/callees in full.
- **`briefmap slice --budget 4000`:** full numbered source of the focal symbol(s), compact 1-hop caller/callee signatures with call-site lines, and covering test anchors.
- **1-hop caller recall:** percentage of direct non-test callers of each focal symbol represented inside the slice packet.

## Results Across 9 Real Repositories (225 Focal Cases)

| Repository | Language | Files | Symbols | Total Tokens | Cold Index | Warm Index | Full Files (med) | `briefmap slice` (med) | Context Saved | 1-Hop Caller Recall |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `unleak` | Go | 41 | 275 | 109,146 | 50.0 ms | **4.9 ms** | 30,337 tok | 970 tok | **-94.7%** | 100.0% |
| `reproof` | Rust | 15 | 148 | 78,013 | 44.1 ms | **2.6 ms** | 21,674 tok | 689 tok | **-95.0%** | 100.0% |
| `unphone` | Go | 19 | 135 | 53,852 | 22.0 ms | **2.6 ms** | 14,398 tok | 860 tok | **-94.7%** | 100.0% |
| `airghost` | Go | 29 | 118 | 51,636 | 25.4 ms | **2.4 ms** | 9,230 tok | 784 tok | **-93.0%** | 100.0% |
| `unhack` | Go | 20 | 119 | 50,954 | 28.4 ms | **2.2 ms** | 12,464 tok | 622 tok | **-92.3%** | 100.0% |
| `briefmap` | Go | 15 | 124 | 48,808 | 7.3 ms | **2.3 ms** | 11,441 tok | 753 tok | **-93.5%** | 100.0% |
| `undrift` | Rust | 8 | 78 | 30,782 | 27.6 ms | **1.4 ms** | 9,859 tok | 715 tok | **-92.8%** | 100.0% |
| `unskill` | Go | 15 | 69 | 29,982 | 19.4 ms | **1.6 ms** | 7,952 tok | 868 tok | **-88.7%** | 100.0% |
| `unpipe` | Go | 9 | 58 | 22,048 | 16.5 ms | **1.2 ms** | 10,005 tok | 680 tok | **-92.0%** | 100.0% |

## Reproducing Locally

```sh
briefmap bench --budget 4000 --max-cases 25 .
briefmap cache stats .
```
