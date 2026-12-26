# Empirical Benchmark Results

Measured with `briefmap v1.0.0` (`briefmap bench --budget 4000 --max-cases 25 <repo>`) on Apple Silicon (macOS arm64, Go 1.24, zero external dependencies).

## Methodology

For each repository, `briefmap bench` selects up to 25 non-test functions/methods with the highest non-test caller fan-in and compares:

- **Full touched files (baseline):** total estimated tokens of reading the file containing the focal symbol plus every file containing its direct 1-hop callers/callees in full (the standard agent `rg` + `read_file` pattern).
- **`briefmap slice --budget 4000`:** full numbered source of the focal symbol(s), compact signatures and exact call-site lines of direct callers/callees, and covering test anchors with runnable test commands.
- **1-hop caller recall:** percentage of direct non-test callers of each focal symbol represented inside the slice packet.

Every figure below is directly reproducible against any local repository by running `briefmap bench <path>`.

## Results Across 8 Real Repositories (200 Focal Cases)

| Repository | Language | Files | Symbols | Total Tokens | Index (ms) | Full Files (med tok) | `briefmap slice` (med tok) | Context Saved | 1-Hop Caller Recall | Slice Latency (med) |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `unhack` | Go | 19 | 117 | 50,535 | 16.9 | 12,464 | 622 | **-92.3%** | 100.0% | 0.43 ms |
| `reproof` | Rust | 14 | 146 | 77,666 | 37.0 | 21,674 | 689 | **-95.0%** | 100.0% | 0.34 ms |
| `unleak` | Go | 40 | 273 | 108,737 | 32.1 | 30,337 | 970 | **-94.7%** | 100.0% | 0.97 ms |
| `unphone` | Go | 18 | 133 | 53,429 | 15.9 | 14,398 | 860 | **-94.7%** | 100.0% | 0.47 ms |
| `airghost` | Go | 28 | 116 | 51,213 | 19.5 | 9,230 | 784 | **-93.0%** | 100.0% | 0.44 ms |
| `unskill` | Go | 14 | 67 | 29,549 | 10.0 | 7,952 | 868 | **-88.7%** | 100.0% | 0.28 ms |
| `unpipe` | Go | 8 | 56 | 21,635 | 9.4 | 10,005 | 680 | **-92.0%** | 100.0% | 0.22 ms |
| `briefmap` | Go | 13 | 103 | 38,215 | 5.8 | 8,789 | 645 | **-91.7%** | 100.0% | 0.34 ms |

## Reproducing Locally

```sh
briefmap bench --budget 4000 --max-cases 25 .
briefmap bench --budget 4000 --json /path/to/your-repo
```
