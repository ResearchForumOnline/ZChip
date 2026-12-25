# ZChip as One Algorithm — the equation form (P14, Phase 1)

**Status:** Formalisation, written 25 December 2026 (P14 lane, at Brady's
directive: "make ZChip into an algorithm equation, then test and adapt
different variations"). Every equation below is traceable to a result file
that measured it; the trace is given in the right margin of each definition.
Nothing in this document is a new claim — it is the existing, verified
system written as one algorithm with named knobs, so that Phase 2 can vary
the knobs and nothing else.

**Engine note (standing constraint):** the algorithm's primitives are
Brady's ZMath Code 0.1.8 operations (`pack5`, `valid14`, `from14`,
`recover14`, `zdot`, the funnel split/join, the C17 compiled lane). The
formalisation describes them; it does not replace them.

---

## 0. Notation

| Symbol | Meaning |
|---|---|
| $r \in \{0,\dots,31\}$ | a 5-bit payload |
| $q \in \{-16,\dots,15\}$ | a signed value, $q = \sigma(r)$, $\sigma(r) = r$ if $r \le 15$, else $r-32$ (his `signed5`; P8 correctness gate: payload 16 ↔ −16) |
| $W(r) \in \{0,1\}^{14}$ | the V14 codeword for payload $r$ |
| $\lvert x \rvert$ | Hamming weight of a bit string $x$ |
| $d_H(x,y)$ | Hamming distance |
| $\oplus$ | bitwise XOR |
| $\theta(k) = \pi(2k-31)/32$ | the V14-native rotation angle for rank $k$ (DESIGN.md §2.1) |

---

## 1. The word map and the mirror law  *(knob: codebook $C$)*

$$
W : \{0,\dots,31\} \longrightarrow \{0,1\}^{14}, \qquad W = \texttt{pack5}.
$$

Measured properties of Brady's published table (`data/vocabulary.csv`,
extracted and verified in P2):

$$
\lvert W(r) \rvert = 7 \;\; \forall r \quad\text{(constant weight)}, \qquad
d_{\min} = \min_{r \ne r'} d_H\bigl(W(r), W(r')\bigr) = 6 .
$$

**The mirror law** — the codebook's defining symmetry, with mask
$M = \texttt{0x3FFC}$:

$$
\boxed{\; W(31 - r) \;=\; W(r) \;\oplus\; \texttt{0x3FFC} \;}
$$

i.e. payload complementation is bit complementation on the twelve high
bits (bits $\{0,1\}$ are fixed by the mask; P10 §3). A direct consequence
used by the tie-breaking knob in §7: every mirror pair $\{W(r), W(31-r)\}$
meets in exactly one bit position, so $d_H(W(r), W(31-r)) = 12$.

*Storage cost, always printed beside any win:* 14 bits per 5-bit payload
= **2.8× dense packing** (56 vs 20 bytes per 32 values; DESIGN.md §2.3.6;
P3 measured 596,049,920 B → 1,668,946,878 B = 2.8000×).

*Trace: P2 (table verification, $d_{\min}$, weights); P10 §3 (mirror-pair
structure).*

## 2. The decoder  *(knobs: decoder rule $D$, tie-breaking $T$)*

Let $\hat w \in \{0,1\}^{14}$ be a received (possibly damaged) word and

$$
\mathcal{N}(\hat w) = \arg\min_{r} \, d_H\bigl(\hat w, W(r)\bigr), \qquad
d^*(\hat w) = \min_{r} \, d_H\bigl(\hat w, W(r)\bigr).
$$

**recover14** (his rule; $D$ = `recover14`):

$$
\operatorname{recover14}(\hat w) =
\begin{cases}
r, & \text{if } \mathcal{N}(\hat w) = \{r\} \text{ and } d^*(\hat w) \le 2,\\[2pt]
-1 \;(\text{reject}), & \text{otherwise.}
\end{cases}
$$

**Why $D$ is not a free knob.** Because $d_{\min} = 6$, the radius-2
balls around codewords are disjoint, so at $d^* \le 2$ the nearest
codeword is always unique. P10 §2 proved the converse direction that
matters: *any* decoder achieving 100% recovery at ≤2 flips must agree
with `recover14` on every pattern with $d^* \le 2$. The frozen
guarantees therefore **force** $D$; the only decoder freedom lives at
$d^* \ge 3$, and that freedom is the separate knob $T$ (§7). P14 varies
$T$, never $D$.

Measured behaviour of `recover14` (exhaustive, all 32 payloads × every
flip pattern; P2):

| flips $k$ | patterns | recovered | rejected | silently wrong |
|---|---|---|---|---|
| 1 | 448 | 448 (100%) | 0 | **0** |
| 2 | 2,912 | 2,912 (100%) | 0 | **0** |
| 3 | 11,648 | 0 | 11,648 (100%) | **0** |

*Trace: P2 (exhaustive sweeps, cross-validated through his binary on all
15,008 decodes); P10 §2 (decoder forcing).*

## 3. The direction score (phasedot) and the funnel's scoring role

The chip's readout layer works with the six axis directions
$\mathcal{A} = \{+X,-X,+Y,-Y,+Z,-Z\}$ (unit vectors $a, b \in \mathbb{R}^3$).
The **direction score** is

$$
\boxed{\; s(a,b) \;=\; \frac{1 + a \cdot b}{2} \;}
$$

so $s \in \{1, \tfrac12, 0\}$ on axis pairs (aligned / orthogonal /
opposed). The 36 ordered pairs $(a,b) \in \mathcal{A}^2$ are the H1
direction comparisons; $s(a,b)$ is their exact reference value ("the
exact phasedot values", P7-spec Part 2), against which hardware readout
is graded (frozen bar: calibrated MAE ≤ 0.02, DESIGN.md P5).

In the control layer the same score is the funnel's *scoring kernel
shape*: a stored row of quantised weights $v = (v_1,\dots,v_n)$,
$v_i \in \{-15,\dots,15\}$, is scored against an input $x$ by the
integer dot product computed by `zdot` over V14 words, and the
direction-score workloads of P8 §A are exactly passes of the form
$\operatorname{score}(v, x) = \sum_i v_i x_i$ followed by argmax over
rows (the digit-model pass: 60 prompts × 80 centroids × 64, checksum
8106 in every arm). The classical half of phasedot — $(1+a\cdot b)/2$ —
is what the quantum layer's `orient`/`unorient` pairs estimate on
hardware; the integer `zdot` pass is its control-layer sibling. Both
are graded against exact arithmetic, never against each other.

*Trace: DESIGN.md §1/§2.1 (six labels, 36 comparisons); P7-spec Part 2
(exact phasedot reference); P3/P8 §A (zdot scoring passes).*

## 4. The funnel transforms  *(knob: funnel form $F$)*

The funnel is the storage codec: a split/join pair between a payload
byte stream and a `.z14` word stream (his `zmath encode` / `zmath
decode`, chunked at his 8 MiB CLI input limit — 72 chunks for the full
model file).

$$
\operatorname{Enc}_F : \{0,\dots,255\}^{*} \to \{0,1\}^{14\,*},
\qquad
\operatorname{Enc}_F(B) = \bigl\lVert_{j} \; W\bigl(\beta_j(B)\bigr),
$$

where $\beta_j(B)$ is the $j$-th 5-bit payload of the stream $B$ under
the funnel's packing, and $\lVert$ is concatenation; and

$$
\operatorname{Dec}_F = \operatorname{Enc}_F^{-1} \circ \operatorname{recover14}^{\,*}
$$

i.e. decode applies `recover14` wordwise and repacks. On undamaged
input $\operatorname{Dec}_F \circ \operatorname{Enc}_F = \mathrm{id}$
**exactly** (P3: whole 0.6B model round trip byte-identical, SHA-256
match on all 72 chunks; value-level round trip 596,049,920 values, 0
mismatches). The knob $F$ is the *execution form* of the same
transform — serial, par2, par4 — which P8 §C measured without changing
the function: encode 35.47 / 26.38 / **26.20 s**, decode 15.51 / —
/ **12.28 s** (par4 champions; NumPy reimplementation 46.30 / 23.60 s).

*Trace: P3 (round trip); P8 §C (execution forms); P9 §A (the same
decode path driven as the scrub, §6).*

## 5. Storage of a model: quantisation + scale armour  *(knob: armour $A$)*

A float tensor is stored row-wise (P3's transformation, recorded
exactly there). For row $v = (v_1,\dots,v_n)$ of dequantised floats:

$$
s_{\text{row}} = \frac{\max_i \lvert v_i \rvert}{15}, \qquad
q_i = \operatorname{clip}\bigl(\operatorname{round}(v_i / s_{\text{row}}),\, -15,\, 15\bigr),
$$

each $q_i$ stored as the single V14 word $W(q_i \bmod 32)$. The
float→int step is the only lossy step in the whole algorithm
(quantisation RMSE 0.00744 on the 0.6B model; P3); everything after it
is exact.

**The armour knob.** P3 found the scale table was the format's one
unprotected component: scales stored as raw float32 gave
**320,000 / 320,000 silently wrong** under single-bit scale faults.
P3b closed it. With $A = \mathrm{on}$, a scale's exact 32-bit pattern
$b = \operatorname{bits}(s_{\text{row}}) \in [0, 2^{32})$ is decomposed
into seven 5-bit payloads

$$
p_i = (b \gg 5i) \;\&\; 31, \qquad i = 0,\dots,6 \quad (p_6 \le 7),
$$

each stored as $W(p_i)$: 7 words = 98 bits per scale. The decomposition
is a bijection on float32 patterns, so decoding is bit-identical by
construction — and measured so: all 496,113 scales round-trip exactly;
silently-wrong at ≤2 flips in the 98-bit stored form: **0** in
980,000 + 47,530,000 cases; 0 also at 3 flips in 1,520,960,000
patterns (bonus beyond the bar). Price: scale table 1,984,452 B →
6,077,385 B; total stored model **+0.392%**. With $A = \mathrm{off}$
the format is P3's original: weights protected, scales naked. $A$ is
therefore the algorithm's *known-harm control*: any future variation
that turns armour off must beat a documented 320,000/320,000 failure,
in print.

*Trace: P3 (quantisation, scale-fault finding); P3b (decomposition,
sweeps, byte accounting).*

## 6. The vault scrub  *(operator; counters are part of the algorithm)*

For a stored word stream $\hat w_1, \dots, \hat w_N$ the scrub is the
operator

$$
\operatorname{Scrub}(\hat w_1,\dots,\hat w_N)
= \bigl( \operatorname{recover14}(\hat w_1), \dots, \operatorname{recover14}(\hat w_N) \bigr)
$$

together with its three counters, which are outputs of the algorithm,
not diagnostics:

$$
n_{\text{valid}} = \#\{j : \hat w_j \in C\}, \quad
n_{\text{rec}} = \#\{j : d^*(\hat w_j) \in \{1,2\},\ \operatorname{recover14} \ne -1\}, \quad
n_{\text{rej}} = \#\{j : \operatorname{recover14}(\hat w_j) = -1\},
$$

and the silently-wrong count $n_{\text{sil}}$, which the frozen
guarantees require to be **0** at ≤2 flips per word (it is not directly
observable on unknown data — that is precisely why the guarantees are
stated as theorems of the code, §2, and verified exhaustively in P2).
On the clean full model file the scrub reads $n_{\text{invalid}} =
n_{\text{mismatch}} = 0$ over all 596,049,920 words (P8 §D). Scrub
*throughput* is itself a champion metric with a history: raw LUT pass
54.3M words/s vs his cli-decode 48.5M (0.89×, "the 11% price of the
guarantee", P8 §D) — then **beaten** in P9 §A by driving his own decode
path properly (par4 → tmpfs sink: 89.0M words/s, guarantee re-verified
end-to-end at the new configuration, SHA-256 gate over all
596,049,920 words).

*Trace: P8 §D (scrub arms, counters); P9 §A (gap beaten).*

## 7. Tie-breaking at distance ≥ 3  *(knob: $T$)*

At $d^*(\hat w) \ge 3$ the decoder must reject (any acceptance risks a
silent error), but *which* patterns are silently wrong under a
hypothetical accepting rule — and how a reject/accept policy shapes
the six-flip guard metric — is a property worth varying, because P10
left exactly one decoder-side question open: both six-flip metrics
were proved codebook-only **for the frozen decoder**. P14 defines $T$
as a policy applied only where $D$ is silent ($d^* \ge 3$):

- $T_0$ (**reject-all**, stock): every $d^* \ge 3$ pattern rejects.
  The six-flip silently-wrong counts under $T_0$ are the published
  ones: exact landings $S_6$ and full-decoder $S_{6\mathrm{full}}$
  (P10 §1: V14 672 / 34,720; F 640 / 34,944; F′ 524 / 35,756;
  RM14 224 / 20,832).
- $T_1$ (**mirror-consistent acceptance**, the P14 candidate): at
  $d^* \in \{3,4,5\}$, accept the unique nearest codeword $W(r)$ only
  if its mirror partner is *not* also within distance $d^*+2$ of
  $\hat w$ — i.e. the damage has not confused the word with its own
  mirror image, the confusion the mirror law makes structurally
  privileged (§1: mirror pairs sit at distance 12, the code's
  diameter). Otherwise reject. $T_1$ never fires at $d^* \le 2$, so
  the frozen guarantees are untouched by construction; what it can
  change is only the $d^* \ge 3$ ledger: some patterns $T_0$ counts
  as rejected become recovered-or-silent, and the spec (Phase 2)
  states in advance which direction counts as a win.

*Trace: P10 §2 (decoder forcing — $T$ is the only decoder freedom);
P10 §1 (the $S_6$ / $S_{6\mathrm{full}}$ ledger $T$ acts on).*

**Correction and outcome (25 Dec 2026, from P14 — read this before
using $T_1$ as defined above):** the $T_1$ band $\{3,4,5\}$ as first
drafted would have broken the frozen 3-flip guarantee (accepting a
different nearest word at $d^* = 3$ manufactures silent errors at
exactly 3 flips); the prespecified band is $\{4,5\}$ (P14-spec §2).
P14 then measured $T_1$ and its $d^* = 6$ successor $T_2$ on all
three codebooks: $T_1$ never fires on V14 or F′, and on F640 its 600
acceptances are all wrong (a six-flip pattern is at distance 6 from
its sent word, so any acceptance at $d^* \le 5$ is wrong by
construction); $T_2$'s pool is empty on all three codebooks; and an
oracle tie-break at $d^* = 6$ could recover at most 2,368 of 96,096
patterns on V14 (0 on F′). **The decoder axis at six flips is closed:
$T_0$ (reject-all) stands as the algorithm's tie policy, and the
six-flip ledger is a codebook property against the whole
nearest-neighbour policy family** (P14.md §3).

## 8. The router  *(the algorithm's decision function)*

For kernel $K$ and workload $W$ on machine $m$:

$$
\boxed{\;
\operatorname{route}(K, W, m) =
\begin{cases}
\text{ZMath kernel path}, &
\text{if } \operatorname{cert}(K) \;\wedge\; \operatorname{calwin}(K, m),\\[4pt]
\text{host fallback}, & \text{otherwise,}
\end{cases}
\;}
$$

where $\operatorname{cert}(K)$ is a ZChip Code certificate (kernel,
workload shape and size range, both medians, ratio, machine, date,
protocol item — ARCHITECTURE.md §6) and $\operatorname{calwin}(K, m)$
is a *local* calibration win on this machine: the shipped reference
benchmark, run on $m$, confirms the kernel beats its control there
(the P8 candidacy rule: beat **every** rival by ≥10% on medians).
Every routed result is verified against the kernel's contract
(bit-exact output or V14 validation); any mismatch, missing
certificate, or expired benchmark falls back silently and logs
locally. Fallback is the default state; a certified route is a
temporary, verifiable replacement for it (ARCHITECTURE.md §4).

The current certificate candidates, all from P8 under the frozen
≥10% rule: **cold load** 12.99 s vs 43.18 s (3.32×, lazy-mmap caveat
attached permanently); **funnel encode** 26.20 vs 46.30 s (1.77×);
**funnel decode** 12.28 vs 23.60 s (1.92×); **agent-scale direction
scoring** (C17, ≤128-length vectors) 1.37 ms vs NumPy 1.98–2.10 ms.
Non-candidates, printed with the same standing: large-matrix cells
(NumPy), sampling (cached multinomial — P9 §C proved the plateau to
64M shots), the counter task (classical, P4).

*Trace: ARCHITECTURE.md §4/§6 (router contract, certificates);
P8 (candidates); P9 §C (sampling plateau).*

## 9. The algorithm, end to end

```
ZCHIP(C, D=recover14, F, A, S, T):
  STORE:    for each row: s_row ← max|v|/15; q_i ← clip(round(v_i/s_row), −15, 15)
            words ← Enc_F( payloads(q) )                      (§4, §5)
            if A = on:  scales ← Enc_F( seven-payload decomposition of bits(s_row) )
            if A = off: scales ← raw float32                   (known-harm control)
  SCRUB:    (n_valid, n_rec, n_rej) ← Scrub(words)             (§6)
            require n_rej = 0 on a clean vault; any reject is surfaced, never hidden
  COMPUTE:  for each offered operation (K, W) on machine m:
              if route(K, W, m) = kernel path:                 (§8)
                  y ← S_K( Dec_F(words) )        — S ∈ {naive, zdot, C17}  (§3)
                  verify y against the kernel contract; on mismatch → fallback
              else: y ← host fallback
  DECODE of any single word always passes through D with tie policy T   (§2, §7)
```

## 10. The knob list (Phase 2's entire variation space)

| Knob | Name | Values in this study | Status |
|---|---|---|---|
| $C$ | codebook | V14 stock · F-640 challenger · F′-524 challenger (P10 §8) | varied |
| $D$ | decoder rule | `recover14` | **fixed — forced by the guarantees (P10 §2)** |
| $F$ | funnel form | serial · par4 (P8 §C champions) | varied on the speed subset |
| $A$ | scale armour | on (P3b) · off (P3, known-harm control) | varied |
| $S$ | scoring kernel | naive loop · `zdot` · C17 lane (P8 §A arms) | varied on the speed subset |
| $T$ | tie-breaking at $d^* \ge 3$ | $T_0$ reject-all · $T_1$ mirror-consistent (§7) | varied |

**One line, for the report:** the knobs are
$C \in \{\text{V14}, F_{640}, F'_{524}\}$, $D = \texttt{recover14}$ (forced),
$F \in \{\text{serial}, \text{par4}\}$, $A \in \{\text{on}, \text{off}\}$,
$S \in \{\text{naive}, \texttt{zdot}, \text{C17}\}$, $T \in \{T_0, T_1\}$ —
and every other part of the algorithm is fixed by a proof or a frozen
protocol, which is exactly what makes the Phase 2 grid a measurement
and not a fishing trip.

**Amendment — 25 December 2026 (P15; adopted by Brady).** The stock
setting of knob $C$ is no longer a single codebook. P15 varied a knob
the Phase 2 grid did not have — the codebook *per role* — under the
frozen P14 criterion, and its winning assignment **R3** has been
adopted by Brady as the stock configuration: $C(\text{row}) = $ V14 on
HI50s (the 196,551 highest-sensitivity rows, P3's ranking), F′-524 on
LO50s (the remaining 299,562 rows); scales always V14, armour $A$ =
on; $D$ and $T$ unchanged. In §9's STORE step, each row's payloads are
encoded under that row's assigned codebook, and the role map ships
with the artefact as hash-pinned data (ARCHITECTURE.md, stored form
v2 amendment). In §6, the scrub validates each word against its row's
assigned table only — a word valid under the other codebook but not
the assigned one is invalid for that row and enters the recover/reject
path against the assigned table — and the counters are kept split by
assigned codebook as well as in total. File-exact result: $S_6$
598.017 against uniform-V14's 672 (−11.01%), $S_{6\mathrm{full}}$
35,237.879 against 34,720 (+1.49%, inside tolerance). The grid in §10
stands as measured: its $C$ axis was uniform, and its conclusion —
no *uniform* variation is a solid win — is exactly what the per-role
axis escaped.

---

*Phase 1 of P14. The prespecification of the variation study is
`zchip/results/P14-spec.md`; the results are `zchip/results/P14.md`.
Brady's repos untouched; nothing published.*
