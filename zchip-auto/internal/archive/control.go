//go:build windows && amd64

package archive

import (
	"errors"
	"time"
)

var profileNames = []string{"balanced", "guarded", "eager", "coil"}
var waveNames = []string{"low", "normal", "high", "short", "coil"}

type change struct {
	AtMS                                int64
	Block, Limit, Pressure, Trend, Word int
	AvailableMiB                        int64
	Valid                               bool
	Signal, Reason                      string
}
type controller struct {
	sixOK, fourCore         bool
	still                   int
	profile, cores          int
	prev                    counters
	read                    func() counters
	now                     func() time.Time
	latest, avg, calm, team int
	valid                   bool
	hold                    time.Time
}

const sampleGap = 55 * time.Millisecond
const minMemory = 768

func (c *controller) tick() bool {
	gap := sampleGap
	if c != nil && c.fourCore {
		gap = 2 * sampleGap
	}
	if c == nil || c.now().Sub(c.prev.when) < gap {
		return false
	}
	next := c.read()
	dt := next.when.Sub(c.prev.when)
	pressure, valid := outside(c.prev, next, c.cores)
	c.updateSix(next, valid && dt >= gap && dt <= 2*time.Second)
	c.prev = next
	if dt > 2*time.Second || dt < gap || !valid || next.ram < 0 {
		c.valid = false
		c.latest = 1000
		c.avg = 1000
		c.calm = 0
		c.team = 2
		return true
	}
	c.latest = pressure
	if !c.valid {
		c.avg = pressure
	} else {
		c.avg = (c.avg + 2*pressure + 1) / 3
	}
	c.valid = true
	if pressure <= 160 {
		c.calm = min(c.calm+1, 10)
	} else {
		c.calm = 0
	}
	return true
}
func (c *controller) choose(maximum, waiting int) (int, string, string, int, error) {
	if maximum < 1 || maximum > 4 || waiting < 0 {
		return 0, "", "", 0, errors.New("out of bounds")
	}
	// A short file can temporarily cap the pool. The next large file
	// still needs a genuine promotion, even if a previous one used four.
	// Preserve the smoothed pressure and cooldown across queue entries.
	if maximum < 4 || !c.valid {
		c.team = 2
	}
	if !c.valid {
		return min(maximum, 2), "normal", "Starting with a light load", 0, nil
	}
	instant, e := checked("capacity_word", int64(c.latest))
	if e != nil {
		return 0, "", "", 0, e
	}
	trend, e := checked("capacity_word", int64(c.avg))
	if e != nil {
		return 0, "", "", 0, e
	}
	spare := int64(1)
	if c.prev.ram < minMemory {
		spare = 0
	}
	locked := int64(0)
	if c.prev.when.Before(c.hold) {
		locked = 1
	}
	prev := max(2, c.team)
	n, e := checked("choose_team", int64(c.profile), int64(maximum), int64(prev), int64(instant), int64(trend), int64(c.calm), int64(waiting), spare, locked)
	if e != nil || n > maximum || n != 1 && n != 2 && n != 4 {
		return 0, "", "", 0, errors.New("unsafe worker limit")
	}
	if maximum >= 4 {
		if n == 2 && prev == 4 {
			c.hold = c.prev.when.Add(155 * time.Millisecond)
		}
		c.team = n
	}
	wave, e := checked("choose_wave", int64(c.profile), int64(n), int64(instant), int64(trend), spare, int64(waiting))
	if e != nil || wave < 0 || wave >= len(waveNames) {
		return 0, "", "", 0, errors.New("invalid work signal")
	}
	reason := "Reserving capacity for other programs"
	switch {
	case spare == 0:
		reason = "Free memory is limited"
	case maximum < 4:
		reason = "Small job or limited capacity"
	case n == 4:
		reason = "Processor capacity available"
	case locked == 1:
		reason = "Waiting for a steady load"
	case waiting < 5:
		reason = "Finishing the remaining blocks"
	}
	return n, waveNames[wave], reason, instant, nil
}

// Use the controller from the single producer. Worker goroutines see only
// the limit on the pool. No thread polls anything between jobs.
type dispatcher struct {
	trial           *comparison
	cfg             options
	ceiling, active int
	signal          string
	plan            [20]int
	ceilingDepth    int
	brief           bool
}

func (d *dispatcher) adjust(r *report, block, waiting int, start time.Time, first bool) error {
	c := d.cfg.control
	if d.brief && !first {
		return nil
	}
	var changed bool
	if c != nil {
		changed = c.tick()
	}
	if !first && !changed && (d.trial == nil || !d.trial.force) {
		return nil
	}
	n, w, reason, code := d.ceiling, d.cfg.signal, "Fixed worker limit", 0
	if w == "" || w == "auto" {
		w = "normal"
	}
	var e error
	if c != nil && first && c.profile == 0 {
		ram := c.prev.ram
		if !c.prev.valid || c.cores < 1 || c.cores > 64 {
			ram = -1
		}
		var measured int64
		if c.valid {
			measured = 1
		}
		choice, err := checked("short_team", int64(waiting), r.Bytes, int64(d.ceiling), ram, int64(c.latest), measured)
		if err != nil {
			return err
		}
		if choice != 0 {
			d.brief = true
			n = choice
			c.team = 2
			c.calm = 0
			reason = "Short job, using the size limit"
			if choice < d.ceiling {
				reason = "Short job, reserving capacity"
			}
		}
	}
	if c != nil && !d.brief {
		var chosen string
		n, chosen, reason, code, e = c.choose(d.ceiling, waiting)
		if e != nil {
			return e
		}
		if d.cfg.signal == "auto" || d.cfg.signal == "" {
			w = chosen
		}
	}
	if d.trial != nil {
		n, w, reason = d.trial.plan(c, n, w, reason)
	}
	if n == 1 {
		reason = "One unit is enough for this job"
	}
	ch := change{AtMS: time.Since(start).Milliseconds(), Block: block, Limit: n, Signal: w, Reason: reason, Word: code}
	if c != nil {
		ch.Pressure = c.latest
		ch.Trend = c.avg
		ch.Valid = c.valid
		ch.AvailableMiB = c.prev.ram
	}
	if d.cfg.trace && len(r.History) < 512 {
		r.History = append(r.History, ch)
	}
	r.Samples++
	if n != d.active || w != d.signal {
		p, limit, e := admissionPlan(n, w)
		if e != nil {
			return e
		}
		if n != d.active && d.active > 0 {
			r.Switches++
		}
		d.plan = p
		d.signal = w
		d.active = n
		if first {
			d.ceilingDepth = limit
			if c != nil && !d.brief {
				d.ceilingDepth = 3 * d.ceiling
			}
			r.FirstUnits = n
			r.Schedule = p
		}
		r.Units = max(r.Units, n)
		r.FinalUnits = n
		r.Signal = w
		if d.cfg.notify != nil {
			d.cfg.notify.mode(n, w, reason)
		}
	}
	return nil
}
