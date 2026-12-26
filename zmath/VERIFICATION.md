# ZMath program verification

ZMath Code 0.1.8 and ZChip Code 0.2.0 on Windows x64 returned matching
output for `check` and `run` on all four `.zm` files and `phase.zq`.
The wrapper used `ZCHIP_CODE_CONFIG` pointing to
`zchip-code/config.example.json`, with the verified engine on PATH.

| Program | Result |
|---|---|
| `codebooks.zm` | All 32,768 generated states matched independent distance checks against the tables in both Auto and Server. Each role had 32 clean, 3,360 correctable and 12,992 rejected inputs. Minimum distance was six. |
| `vault.zm` | All 65,536 combinations of a raw 14-bit input and a slot round-tripped. A mixed group with a rejected word returned −1. A valid substitution passed word checks. |
| `bench.zm` | 131,072 products per vector method agreed with the scalar result of −8,192. The profiler reported 65,600 modeled cycles in total. |
| `phase.zm` | All 192 decisions matched `zchip-code phase` and the P20 reference. Maximum absolute differences were 6.34 × 10⁻¹⁷ or less for mean squared error and 2.78 × 10⁻¹⁷ or less for aggregate RMSE. |
| `phase.zq` | The X expectation was −0.9951847266721972, matching sin(−17π/32). |

The sweep selected both angles for 40, 56 and 64 of the 64 targets at
128, 1,024 and 8,192 shots per axis. Invalid word, group, workload,
payload, axis and shot inputs failed their boundary checks.

For a reproducible table check, run `zmath call codebooks.zm emit` and
parse each line as an integer. Concatenate the 16,384 low bytes followed
by the 16,384 high bytes. The resulting 32,768-byte buffer has SHA-256
`51e2c4fae8d8088d080cefced4785562ec8b5c4b57cb73b7e0d3139e4368a60d`.
Both `zchip-auto/codebooks.lut` and `zchip-server/codebooks.lut` match
this digest. It covers the binary tables, independent of text line endings.
