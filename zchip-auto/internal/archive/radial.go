//go:build windows && amd64

package archive

import (
	"compress/flate"
	"errors"
	kflate "github.com/klauspost/compress/flate"
	"io"
	"math"
	"time"
)

type streamCodec interface {
	io.WriteCloser
	Flush() error
	Reset(io.Writer)
}

func (cfg options) makeCodec() (streamCodec, error) {
	if cfg.tuned {
		return kflate.NewWriter(io.Discard, cfg.level)
	}
	return flate.NewWriter(io.Discard, cfg.level)
}

type unitMetrics struct {
	Parts, Simulated, Gates int
	InTwo, InFour, InSix    int
	First, Last             int64
}
type unitState struct {
	amplitudes [4]float64
	mu         unitMetrics
}

func (u *unitState) rotate(bit int, half float64) {
	s, c := math.Sincos(half)
	for i := 0; i < 4; i++ {
		p := i | (1 << bit)
		if p == i {
			continue
		}
		a, b := u.amplitudes[i], u.amplitudes[p]
		u.amplitudes[i], u.amplitudes[p] = a*c-b*s, b*c+a*s
	}
	u.mu.Gates++
}

// This CPU unit has its own two-qubit state, V14 address calculations,
// dictionary and compressor. Only input-independent references are shared.
func (u *unitState) project(k, j int) (int, error) {
	a, b := (19-k+8*j)%32, (k+8*(j+1))%32
	u.amplitudes = [4]float64{1, 0, 0, 0}
	u.rotate(0, float64(2*a-31)*math.Pi/64)
	u.rotate(1, float64(2*b-31)*math.Pi/64)
	u.amplitudes[1], u.amplitudes[3] = u.amplitudes[3], u.amplitudes[1]
	u.mu.Gates++
	u.rotate(0, math.Pi/8)
	p, q, r, s := u.amplitudes[0]*u.amplitudes[0], u.amplitudes[1]*u.amplitudes[1], u.amplitudes[2]*u.amplitudes[2], u.amplitudes[3]*u.amplitudes[3]
	radius := 1 - 49*float64(k)/(101*19)
	x := (3*(p-q+r-s) + p - q - r + s) * 0.25
	y := int(32768.5 + 32767*radius*x)
	if y != int(spiralROM[4*k+j]) {
		return 0, errors.New("spiral differs from ZMath")
	}
	return y, nil
}
func (e *encoder) samples(seq, length int) (p [4]int, err error) {
	k := seq % 20
	if e.cfg.route == "twist" {
		k = (7*seq + 3) % 20
	}
	for j := 0; j < 4; j++ {
		var y int
		switch e.cfg.route {
		case "", "classic":
			p[j], err = offset(e.cfg.policy, seq, j, length)
			if err != nil {
				return p, err
			}
			continue
		case "center":
			y = 32768
		case "table":
			y = int(spiralROM[4*k+j])
		case "orbit", "mirror", "twist", "pinwheel", "paired":
			level, arm := k, j
			if e.cfg.route == "pinwheel" || e.cfg.route == "paired" {
				v := int64(0)
				if e.cfg.route == "paired" {
					v = 1
				}
				idx, er := checked("visit_ring", int64(seq), int64(j), v)
				if er != nil || idx < 0 || idx >= 80 {
					return p, errors.New("spiral projection index out of range")
				}
				level, arm = idx/4, idx%4
			}
			y, err = e.chip.project(level, arm)
			if err != nil {
				return p, err
			}
			if j == 0 {
				e.chip.mu.Simulated++
			}
			if e.cfg.route == "mirror" {
				y = 65535 - y
			}
		default:
			return p, errors.New("unsupported probe layout")
		}
		p[j], err = checked("probe_offset", int64(length), probeWidth, int64(j), int64(y), phaseROM[4*k+j][0])
		if err != nil || p[j] < length*j/4 || p[j]+probeWidth > length*(j+1)/4 {
			return p, errors.New("invalid ZMath range")
		}
	}
	return
}
func (e *encoder) measured(t *block, begin time.Time) error {
	if e.chip.mu.Parts == 0 {
		e.chip.mu.First = time.Since(begin).Nanoseconds()
	}
	e.chip.mu.Parts++
	err := e.encode(t)
	e.chip.mu.Last = time.Since(begin).Nanoseconds()
	return err
}
