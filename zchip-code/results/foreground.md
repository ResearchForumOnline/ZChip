# Deferring automatic model discovery

Before opening model folders, the Windows scheduler checks the existing ZMath power and CPU decision and the one-minute input-idle requirement. A deferred poll keeps the last report and the regular timer. Explicit model checks retain the power, load and disk safeguards. The periodic built-in guide check also waits for inactivity on Windows.

## Windows measurements

One simulated scheduler wake used a disposable Downloads directory. The harness supplied input activity and CPU values, then called the real directory and disk-history functions. It collected no keystrokes or personal files. Six orders compared the [0.3.4 source](https://github.com/ResearchForumOnline/ZChip/commit/dd5e3493599bca6f942e1e999c31773ab126d288), the [reconstructed repair control](../research/repair_control.py) and the historical scheduler.

| Scenario | 0.3.4 ms | Repair update ms | New ms | Open attempts before → after |
| --- | ---: | ---: | ---: | ---: |
| Empty folder, recent input | 7.859 | 7.798 | 0.076 | 135 → 0 |
| One candidate, recent input | 12.065 | 11.145 | 0.011 | 135 → 0 |
| One candidate, CPU at 94% | 9.726 | 9.591 | 0.005 | 135 → 0 |
| Explicit check, recent input | 9.759 | 9.644 | 12.017 | 135 → 135 |
| Automatic check, idle | 9.633 | 9.622 | 10.587 | 135 → 135 |

The test counted calls to CreateFileW while walking path components. This includes failed probes for missing paths. The exact count depends on directory depth. With one named candidate, the previous active-input poll also queried the Windows event log once and recorded 510–511 other process I/O operations. The deferred poll recorded zero for both. The positive controls still called the guard. Windows reported an earlier disk retry, so the normal safeguard deferred further access. The test measured metadata work only.

These are median scheduler times per wake on one Windows x64 PC on 29 December 2026, using Go 1.27.5 and one Go worker. Explicit and idle checks ran a little slower in these samples. The figures do not measure foreground app latency. The synthetic input predicate excludes the cost of the native last-input timestamp lookup. The five-minute timer was advanced by sending a wake directly.

In a [repeat under load](../research/guide/repeat/foreground-pairs.csv) the same deferred cases made no model-path opens. The explicit control took 39.05 ms versus 26.36 ms for the original build, and idle took 25.12 ms versus 25.66 ms. The repeat confirms the avoided calls and shows why timings should not be generalized to other systems.

Verify the [raw data](../research/guide/foreground-pairs.csv) with Python 3. The optional repeat requires Windows, Go, Git and a temporary folder on an ordinary local drive. Use a checkout with the [two public revisions](model-io.md#historical-builds) available locally. The repeat verifies both reconstructed controls before compiling them. Use a new CSV filename.

~~~sh
python zchip-code/research/foreground_probes.py
python zchip-code/research/foreground_probes.py --run local-foreground.csv
~~~
