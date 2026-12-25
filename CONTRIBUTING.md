# Contributing to ZChip

## Welcome scope

- Bug reports.
- **Benchmark replications — especially refutations.** A refuted
  certificate is a contribution: revocations are published in
  CHANGELOG.md with the losing numbers.
- Platform ports of the *edges*: packaging, UI, transport.
- Documentation.

## The engine rule

Contributions may not replace a core component — the V14 codebook, the
funnel kernels, the `.zq` simulator, the router's decisions — with an
external library. Speed work happens inside the ZMath engine. ZChip is
built on [ZMath Code](https://github.com/ResearchForumOnline/ZMath-Code)
(Apache 2.0), which is a separate repository.

## The protocol rule

No benchmark enters `zchip-code/results/` except under a prespecified
protocol item. New workloads need a frozen test first: a dated amendment
to `docs/DESIGN.md`, with the original criteria still reported alongside
the new ones. Pass criteria never move after a run.

## Claims discipline

Contributions may not add public claims. Every public claim traces to
`docs/CLAIMS.md`, which maps each claim to its protocol item, its results
file and — for speed claims — its certificate in `certs/`.

## Contributor licence terms — the CLA

Contributions are made under the **ZChip Contributor Licence Agreement**
in [CLA.md](CLA.md) — settled by the Licensor on 25 Dec 2026. In short:
you keep your copyright; you grant the Licensor a perpetual, worldwide,
royalty-free right to use, modify and license the contribution
**including commercially**, as part of the Software; and you confirm you
have the right to grant it. Do not submit a contribution if you do not
agree to those terms. (This grant is what preserves the Licensor's
ability to offer the Tier 3 commercial licence in LICENSE.md §3; a
sign-off alone, such as a bare DCO, does not — which is why the CLA,
not the DCO, is the mechanism.)
