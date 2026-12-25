# P20 · V14 phase readout on a discrete rotation grid

Protocol recorded 25 December 2026 before the sweep.

For each payload k from 0 to 31, prepare Ry((2k−31)π/32)|0⟩ and measure X and Z separately. The estimands are sin θ and cos θ. Compare the nearest allowed angle with a weighted sum of measurements from the immediately adjacent angles on a π/36 grid. The scope is terminal expectation values of a single Y rotation. No coherent gate replacement, material acceleration or error-correction claim follows.

For step δ and bracketing integer ticks l and h, use a = sin(hδ − θ)/sin δ and b = sin(θ − lδ)/sin δ. The target unit vector equals the sum of the two neighbouring unit vectors weighted by a and b. Split a fixed budget per axis in proportion to a and b, keeping at least one shot per nonzero term. Combine sample means with the original weights. Do not clip the outcome. Include the variance cost and the extra circuit settings.

Use ZMath Code 0.1.8 and Qiskit as independent simulators, and a direct trigonometric reference. Compare all 64 expectations. Require agreement within 1e−10 on the grid and for the reconstructed ideal means. Estimate RMS error across all expectations at 128, 1,024 and 8,192 shots per axis and method. Report the expected RMS (variance plus squared bias) and 128 repeated binomial simulations with fixed seed 20261225. Also run finite-shot Qiskit Aer for one 8,192-shot experiment. Do not select an estimator by looking at measured outcomes. The decision to use the two-angle estimate at each budget is based on its precomputed ideal mean squared error versus nearest-angle substitution. Report all losses. Treat circuit count separately from shots.

For an independent stress test, repeat the analytical comparison with a symmetric readout flip rate of 2% and an uncorrected common rotation offset of +0.01 radians. Report both methods unchanged. This is a synthetic test, separate from hardware. Real-device research, if available, will be recorded separately and will not be used as software certification.

# P21 · Packed CPU scan

Compare the previous unpack-then-scrub procedure to direct inspection of the same packed V14 words, with no file I/O in either timed section. Require equal counters for both tables at all 16,384 possible inputs across four alignment positions, clean and damaged random data, and exact recovery with originals retained. Benchmark 4,000,000 clean words and injected sparse damage. Use a warm-up then 11 or more paired samples, alternating order. Record machine, compiler, time and scope. Retain the existing whole-file hash and dot-product comparisons as separate measurements of different work. Keep the previous research certificates unchanged.
