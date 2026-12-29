# From a polar image to four memory banks

A 1,200 × 1,200 reference supplied by the designer showed an outer circle, a square, an inner ring and a rotating pattern. Sampling 1,440 radial directions gave an outer radius near 503 pixels and an inner radius near 260 pixels. The measured square was about 705 × 708 pixels. An inscribed square for radius 503 would have side 711 pixels. We idealize these shapes about a common center, with positive y pointing up.

For each integer radius from 17 through 215 pixels, take the fourth angular Fourier coefficient of luminance. Fitting a linear angular drift to that component gave about 0.774 − 3.894ρ radians modulo π/2, with ρ the radius divided by 260. This is a fit to one symmetry component, not a unique interpretation of the whole texture. The rounded 45° start and −225° winding fit a discrete 32-phase representation and generate four arms.

For ring i = 0…19 and arm j = 0…3 the rule is

$$ρ_i=(i+1/2)/20,\qquad θ_{ij}=π/4-5πρ_i/4+jπ/2.$$

The signed [ZMath Q](https://github.com/ResearchForumOnline/ZMath-Code/blob/main/docs/Q.md) angle is (2k−31)π/32. Choosing k = (19−i+8j) mod 32 gives the same angle modulo a full turn. [spiral.zm](../../zmath/spiral.zm) encodes k in a V14 word. It simulates Ry and reads Z and X to obtain cos θ and sin θ. Whichever coordinate has larger magnitude identifies the side hit by the ray. Its sign supplies the bank. Odd multiples of π/32 miss all four corners exactly, so every ring selects all four banks once.

The table is generated locally and embedded in the [guide](guide-four-lane.md). Optional [Mind projections](../mind-zmath/) use the table to divide work between two units. The single-sequence medians across 14 rounds were 272.2 ms for a contiguous split, 272.9 ms for alternating blocks, 270.7 ms for the spiral and 273.1 ms for the reflected spiral. The spiral beat the alternating blocks in 8 of 14 trials. These small differences do not justify attributing the speedup to winding. Reusing each activation across four lanes and performing independent work in parallel had much larger effects.

The image is not required to build or run the software. There is no remote inference dependency. The [earlier spiral-spacing study](https://talktoai.org/research/spiral-spacing/) concerns a different sampling problem. Its spacing results are not used as evidence of speed here.
