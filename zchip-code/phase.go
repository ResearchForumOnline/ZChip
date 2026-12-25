package main

// Terminal expectations for a single rotation on the V14 angle grid.
// The weights combine independently measured means, never quantum gates.
import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

const phaseGrid = math.Pi / 36

type phaseTerm struct {
	Tick   int     `json:"tick"`
	Angle  float64 `json:"angle"`
	Shots  int     `json:"shots"`
	Weight float64 `json:"weight"`
	ZQ     string  `json:"zq"`
}
type phasePlan struct {
	Payload        int         `json:"payload"`
	Axis           string      `json:"axis"`
	Theta          float64     `json:"theta"`
	Nearest        []phaseTerm `json:"nearest"`
	Bracket        []phaseTerm `json:"bracket"`
	Recommendation string      `json:"recommendation"`
	NearestMSE     float64     `json:"mse_nearest"`
	BracketMSE     float64     `json:"mse_bracket"`
}
type phaseSweep struct {
	Shots int         `json:"shots"`
	Grid  float64     `json:"grid"`
	Plans []phasePlan `json:"plans"`
}

func phaseMean(axis string, theta float64) float64 {
	if axis == "X" {
		return math.Sin(theta)
	}
	return math.Cos(theta)
}

func (p phasePlan) mse(terms []phaseTerm) float64 {
	mean, variance := 0.0, 0.0
	for _, v := range terms {
		x := phaseMean(p.Axis, v.Angle)
		mean += v.Weight * x
		variance += v.Weight * v.Weight * (1 - x*x) / float64(v.Shots)
	}
	bias := mean - phaseMean(p.Axis, p.Theta)
	return variance + bias*bias
}

func makePhasePlan(k int, axis string, shots int) phasePlan {
	p := phasePlan{Payload: k, Axis: axis, Theta: float64(2*k-31) * math.Pi / 32}
	tick := p.Theta / phaseGrid
	low := int(math.Floor(tick))
	a := math.Sin(float64(low+1)*phaseGrid-p.Theta) / math.Sin(phaseGrid)
	b := math.Sin(p.Theta-float64(low)*phaseGrid) / math.Sin(phaseGrid)
	first := max(1, min(shots-1, int(math.Round(float64(shots)*a/(a+b)))))
	term := func(t, n int, w float64) phaseTerm {
		angle := float64(t) * phaseGrid
		readout := angle
		if axis == "X" {
			readout -= math.Pi / 2
		}
		return phaseTerm{t, angle, n, w, fmt.Sprintf("ry 0 %.17f\nprobs\n", readout)}
	}
	p.Nearest = []phaseTerm{term(int(math.Round(tick)), shots, 1)}
	p.Bracket = []phaseTerm{term(low, first, a), term(low+1, shots-first, b)}
	p.NearestMSE, p.BracketMSE = p.mse(p.Nearest), p.mse(p.Bracket)
	p.Recommendation = "nearest"
	if p.BracketMSE < p.NearestMSE {
		p.Recommendation = "bracket"
	}
	return p
}

// Counts are zeros in the circuit order for the selected method. The
// denominator for each circuit is its own planned number of shots.
func (p phasePlan) estimate(method, counts string) (float64, error) {
	terms := p.Bracket
	if method == "nearest" {
		terms = p.Nearest
	} else if method != "bracket" {
		return 0, errors.New("method must be nearest or bracket")
	}
	values := strings.Split(counts, ",")
	if len(values) != len(terms) {
		return 0, fmt.Errorf("%s needs %d zero counts", method, len(terms))
	}
	result := 0.0
	for i, v := range terms {
		n, err := strconv.Atoi(strings.TrimSpace(values[i]))
		if err != nil || n < 0 || n > v.Shots {
			return 0, fmt.Errorf("zero count %d must be an integer in 0..%d", i+1, v.Shots)
		}
		result += v.Weight * (2*float64(n)/float64(v.Shots) - 1)
	}
	return result, nil
}

func runPhase(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("phase", flag.ContinueOnError)
	flags.SetOutput(out)
	shots := flags.Int("shots", 8192, "shots per axis and method, 2 to 1000000000")
	payload := flags.Int("payload", -1, "limit output to one label (0..31)")
	axis := flags.String("axis", "", "X or Z (default both)")
	counts := flags.String("zeros", "", "one zero count for nearest, or low,high for bracket")
	method := flags.String("method", "", "method for counts (nearest or bracket)")
	flags.Usage = func() {
		fmt.Fprintln(out, "Usage: zchip-code phase [options]\nPlan or analyse single-qubit terminal readouts. Offline, no jobs submitted.\nMSE assumes ideal independent shots. Only use counts from the planned shots.")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	*axis = strings.ToUpper(*axis)
	if flags.NArg() != 0 || *shots < 2 || *shots > 1_000_000_000 || *payload < -1 || *payload >= 32 || (*axis != "" && *axis != "X" && *axis != "Z") {
		return errors.New("expected --shots 2..1000000000, optional --payload 0..31 and --axis X or Z")
	}
	sweep := phaseSweep{Shots: *shots, Grid: phaseGrid}
	for k := 0; k < 32; k++ {
		if *payload >= 0 && k != *payload {
			continue
		}
		for _, a := range []string{"X", "Z"} {
			if *axis == "" || *axis == a {
				sweep.Plans = append(sweep.Plans, makePhasePlan(k, a, *shots))
			}
		}
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if *counts != "" || *method != "" {
		if len(sweep.Plans) != 1 || *counts == "" || *method == "" {
			return errors.New("count analysis requires --payload, --axis, --method and --zeros")
		}
		p := sweep.Plans[0]
		estimate, err := p.estimate(*method, *counts)
		if err != nil {
			return err
		}
		return enc.Encode(map[string]any{"plan": p, "method": *method, "estimate": estimate, "shots": *shots, "zeros": *counts, "target": phaseMean(p.Axis, p.Theta)})
	}
	return enc.Encode(sweep)
}

func phaseCheck() bool {
	for k := 0; k < 32; k++ {
		for _, axis := range []string{"X", "Z"} {
			p := makePhasePlan(k, axis, 8192)
			mean, total := 0.0, 0
			for _, v := range p.Bracket {
				total += v.Shots
				mean += v.Weight * phaseMean(axis, v.Angle)
			}
			if total != 8192 || math.Abs(mean-phaseMean(axis, p.Theta)) > 1e-12 {
				return false
			}
		}
	}
	return true
}
