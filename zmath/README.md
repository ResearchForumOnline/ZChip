# Run ZChip in ZMath Code

Start with a damaged four-word sample. You can watch the decoder correct
two neighbouring words, refuse a partial repair and then miss a valid
substitution. Everything runs in memory on your CPU.

Use [ZMath Code 0.1.8](https://github.com/ResearchForumOnline/ZMath-Code/releases/tag/v0.1.8).
From the directory containing these files, run

```sh
zmath check vault.zm
zmath run vault.zm
```

ZChip Code can run the same files. The Windows developer bundle checks
`runtime/zmath.exe` beside ZChip Code before searching PATH. If you have
a standalone installation, put `zmath` on PATH or set
`zmath_path` in the file shown by `zchip-code config path`. For example,
on Windows a config file can contain `{"zmath_path":"C:/Tools/ZMath/zmath.exe"}`.
Use the actual location of your executable. If you downloaded a release
binary, substitute its filename for `zchip-code` in these commands.

```sh
zchip-code zmath version
zchip-code check vault.zm
zchip-code run vault.zm
zchip-code call vault.zm inspect 5858
```

The last command finds payload 7. Its clean V14 word is 5857, two bits
away from 5858. Recovery assumes at most two bit flips per word. A
different valid word passes this check, which is why Auto also compares
its managed file to an embedded original.

## Choose a task

| Task | Command | What to look for |
|---|---|---|
| Inspect one invalid word | `zmath call vault.zm inspect 5862` | The decoder rejects the word and returns −1. |
| Pack four payloads | `zmath call vault.zm pack4 0 7 19 31` | Four 14-bit words occupy the seven-byte integer 56091187965611565. |
| Check a damaged group | `zmath call vault.zm scan4 56091187965636141` | Only the differing bits change in the proposed copy. The last line gives the original integer. |
| Audit both codebooks | `zmath run codebooks.zm` | All 16,384 inputs per role are compared with a scalar distance search. |
| Inspect the alternate table | `zmath call codebooks.zm state 145 1` | Role 1 treats 145 as a clean F′-524 word and returns 0. |
| Profile signed arithmetic | `zmath profile bench.zm` | Scalar, integer-vector and stored V14 dot products agree. The profiler reports modeled cycles. |
| Change the workload | `zmath call bench.zm workload 8192 16` | The dot product is −16,384 for vectors of length 8,192, repeated 16 times. |
| Inspect a quantum circuit | `zmath run phase.zq` | Subtract P(1) from P(0) to get the X expectation of payload 7. |
| Compare rotation grids | `zmath run phase.zm` | Expected errors for three budgets and all 64 payload/axis pairs. |

## How the lookup tables work

The `state(word, cb)` function uses codebook 0 for V14 and 1 for F′-524.
It returns 0 for a valid word, payload + 1 for a correctable word and
255 for rejection. The codebook is fixed by the row's role. The two
tables are checked separately.

```sh
zmath call codebooks.zm emit
```

This build entry point writes 16,384 decimal lines in ascending raw-word
order. For word w, line w + 1 packs the V14 state in the low byte and
the F′-524 state in the high byte. The table generator enumerates masks
with zero, one or two changed bits. The independent audit searches for a
nearby codeword by counting differing bits. An overlap fails the audit.

**Auto and Server embed these lookup tables** in their executables.
To compare both checked-in `codebooks.lut` files against fresh ZMath
output, run `go run ./release/maketables/main.go` from the repository
root with Go and ZMath on PATH. The default check leaves both files
unchanged.

## Reproduce the [P20 experiment](../zchip-code/results/P20.md)

```sh
zchip-code call phase.zm plan 7 0 8192
zchip-code phase --payload 7 --axis X --shots 8192
zchip-code call phase.zm ledger 8192
```

In `plan`, give the payload (0–31), axis (0 for X or 1 for Z), and shot
budget per axis. For this example, the two-angle estimate allocates 1,025
shots to tick −20 and 7,167 to tick −19. Each tick is five degrees.
The program compares expected errors before sampling. The two-angle
method needs an extra circuit setting and can lose at small budgets.

`ledger` prints one row per target, with payload, axis, nearest mean
squared error, two-angle mean squared error and selected error. These
are classical simulations of final measurements. No remote service,
provider key or hardware allocation is needed.

See the [verification record](VERIFICATION.md) for measured results.
