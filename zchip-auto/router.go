package main

// The auto-router (ARCHITECTURE.md sections 2.3 and 4).
//
// Whitelist only. A route requires BOTH:
//   1. a valid certificate for the kernel on this machine class, and
//   2. a local calibration win on this machine (bench mode writes
//      calibration.json; lab numbers never overrule the user's own
//      hardware).
//
// Anything else falls back to the host's normal path, silently, and
// the decision is written to a local, user-readable log. Nothing is
// uploaded, ever. Fallback is the default state, not an error.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

// Calibration records this machine's own benchmark outcomes.
type Calibration struct {
	Results      []BenchResult     `json:"results,omitempty"`
	MachineClass string            `json:"machine_class"`
	Date         string            `json:"date"`
	Wins         map[string]bool   `json:"wins"`      // kernel -> locally confirmed win
	Workloads    map[string]string `json:"workloads"` // kernel -> measured input shape
	Details      map[string]string `json:"details"`
}

// LoadCalibration reads calibration.json from the data directory.
// Missing file = no local wins recorded yet.
func LoadCalibration() (*Calibration, error) {
	cal := &Calibration{Wins: map[string]bool{}, Details: map[string]string{}}
	dir, err := DataDir()
	if err != nil {
		return cal, err
	}
	data, err := readBoundedFile(filepath.Join(dir, "calibration.json"), maxCalibrationBytes)
	if errors.Is(err, os.ErrNotExist) {
		return cal, nil
	}
	if err != nil {
		return cal, err
	}
	if err := json.Unmarshal(data, cal); err != nil {
		return cal, err
	}
	if cal.Wins == nil {
		cal.Wins = map[string]bool{}
	}
	if cal.Details == nil {
		cal.Details = map[string]string{}
	}
	return cal, nil
}

// SaveCalibration writes calibration.json to the data directory.
func SaveCalibration(cal *Calibration) error {
	dir, err := DataDir()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(cal, "", "  ")
	if err != nil {
		return err
	}
	if len(data) > maxCalibrationBytes {
		return errFileLimit
	}
	return writeStateFile(filepath.Join(dir, "calibration.json"), data)
}

// The local platform is not presumed to match a reference lab machine.
func MachineClass() string {
	return fmt.Sprintf("local-%s-%s-%dcpu", runtime.GOOS, runtime.GOARCH, runtime.NumCPU())
}

// Decision is one router decision, as written to the local log.
type Decision struct {
	Time     time.Time `json:"time"`
	Kernel   string    `json:"kernel"`
	Workload string    `json:"workload"`
	Routed   bool      `json:"routed"`
	Reason   string    `json:"reason"`
}

// Router makes and logs routing decisions.
type Router struct {
	mu        sync.Mutex
	certs     *CertStore
	cal       *Calibration
	logPath   string
	routed    int64
	fellBack  int64
	decisions []Decision // most recent, newest last, capped
}

// NewRouter builds a router from the loaded stores and opens the
// local decision log in the data directory.
func NewRouter(certs *CertStore, cal *Calibration) (*Router, error) {
	dir, err := DataDir()
	if err != nil {
		return nil, err
	}
	return &Router{
		certs:   certs,
		cal:     cal,
		logPath: filepath.Join(dir, "decisions.jsonl"),
	}, nil
}

// Decide applies the router contract to one offered operation. It
// does not execute anything; it answers "route or fall back", with
// the reason, and logs the answer locally.
func (r *Router) Decide(kernel, workload string) Decision {
	d := Decision{Time: time.Now(), Kernel: kernel, Workload: workload}
	off := readOff()
	class := MachineClass()
	r.mu.Lock()
	cert, ok := r.certs.Lookup(kernel, workload, class)
	switch {
	case off:
		d.Reason = "ZChip is off; falling back"
	case !ok:
		d.Reason = "no valid certificate for this kernel, workload and machine class; falling back"
	case r.cal.MachineClass != class || r.cal.Workloads[kernel] != workload || !r.cal.Wins[kernel]:
		d.Reason = "no matching local calibration win for this workload and machine class; falling back"
	default:
		d.Routed = true
		d.Reason = "certificate " + cert.ProtocolItem + " valid and local calibration confirms a win"
	}
	if d.Routed {
		r.routed++
	} else {
		r.fellBack++
	}
	r.decisions = append(r.decisions, d)
	if len(r.decisions) > 200 {
		r.decisions = r.decisions[len(r.decisions)-200:]
	}
	r.mu.Unlock()
	r.appendLog(d)
	return d
}

func (r *Router) appendLog(d Decision) {
	line, err := json.Marshal(d)
	if err != nil {
		return
	}
	f, err := os.OpenFile(r.logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	f.Write(append(line, '\n'))
}

// Stats returns routing counters and recent decisions for the
// status page.
func (r *Router) Stats() (int64, int64, []Decision) {
	routed, fellBack, recent, _ := r.status(true)
	return routed, fellBack, recent
}

// Copy counters and take the corresponding immutable certificate store
// under the same lock. Only the full dashboard uses the decision history.
func (r *Router) status(history bool) (routed, fellBack int64, recent []Decision, certs *CertStore) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if history {
		recent = append(recent, r.decisions...)
	}
	return r.routed, r.fellBack, recent, r.certs
}

// Reload refreshes certificates and calibration from disk (the
// update channel delivers new certificates as files; section 3.6).
func (r *Router) Reload(cfg Config) error {
	certs, err := LoadCertStore(cfg)
	if err != nil {
		return err
	}
	cal, err := LoadCalibration()
	if err != nil {
		return err
	}
	r.update(certs, cal)
	return nil
}

func (r *Router) update(certs *CertStore, cal *Calibration) {
	r.mu.Lock()
	r.certs = certs
	r.cal = cal
	r.mu.Unlock()
}
