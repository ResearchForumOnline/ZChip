# ZChip — auto edition (skeleton)

A tray-resident background service built on Brady's ZMath Code
engine concepts. It routes only certificate-backed workloads,
keeps weights in the self-checking V14 vault, hosts the embedded
agent, and uploads nothing.

**Status: skeleton.** The certificates file ships empty of speed
claims (`certificates.json` = `{"certificates": []}`), so the
router routes nothing until ZChip Code issues real certificates
from measured results. See `../PACKAGING.md` for what is
functional, stubbed, or awaiting results.

## Run

```
zchip-auto run        # service: status page on 127.0.0.1:38114
zchip-auto bench      # before/after benchmark on this machine
zchip-auto off|on     # the global off switch
zchip-auto self-test  # built-in checks
zchip-auto --help     # everything else
```

Zero configuration: the agent weights file `zchip-mind.v14`
(format: `mind/v14store.py`, "ZCMIND14") is discovered beside the
executable or in the data directory; no path or setting is needed.
If it is absent or fails verification, the agent runs in
rule-based mode and the status page says so.

## Licence

ZChip layer: source-available, noncommercial (ARCHITECTURE.md
section 10). The V14 codebook is Brady's (ZMath Code, Apache 2.0;
Quantum Seal V, CC BY 4.0 — see ZMath-Code/NOTICE).

Shafaet Brady Hussain
ORCID · 0009-0003-3420-7544
