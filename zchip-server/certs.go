package main

// Router certificates (ARCHITECTURE.md section 6, the performance
// contract). A certificate is the only thing that can make a workload
// routable: it records a kernel, the workload shape it was measured
// on, the two medians (ZMath kernel vs best classical control), the
// machine, the date, and the protocol item the measurement descends
// from.
//
// THIS FILE SHIPS EMPTY OF SPEED CLAIMS. Certificates are filled in
// only from measured ZChip Code results (the P8 hunt and its
// successors). Until a certificate exists, the router routes nothing
// for speed — that is the design working, not a missing feature.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Certificate is one measured, routable claim.
type Certificate struct {
	Kernel          string  `json:"kernel"`        // e.g. "zdot"
	Workload        string  `json:"workload"`      // shape description, e.g. "matvec int -15..15, 1024x3072"
	MachineClass    string  `json:"machine_class"` // e.g. "ref-vm-1.5cpu-6gib"
	KernelMedianMs  float64 `json:"kernel_median_ms"`
	ControlMedianMs float64 `json:"control_median_ms"`
	Control         string  `json:"control"` // the classical control that was beaten
	Ratio           float64 `json:"ratio"`   // control / kernel; must be > 1 to route
	Machine         string  `json:"machine"`
	Date            string  `json:"date"`          // ISO date of the measurement
	ProtocolItem    string  `json:"protocol_item"` // e.g. "P8"
	Revoked         bool    `json:"revoked"`
}

// Valid reports whether the certificate currently authorises routing:
// present, not revoked, and an actual measured win (ratio > 1).
//
// SERVER EDITION HARDENING (break-it pass, BREAK.md check B4): the
// stated Ratio must agree with the certificate's own medians —
// ControlMedianMs / KernelMedianMs — within 5%. A certificate whose
// headline ratio contradicts its own recorded measurements is
// internally inconsistent and never authorises a route, however it
// got into the file. (The zchip-auto copy of this file does not yet
// have the cross-check; logged in BREAK.md as a backport candidate.)
func (c Certificate) Valid() bool {
	if c.Revoked || c.Ratio <= 1 || c.KernelMedianMs <= 0 || c.ControlMedianMs <= c.KernelMedianMs {
		return false
	}
	implied := c.ControlMedianMs / c.KernelMedianMs
	diff := implied - c.Ratio
	if diff < 0 {
		diff = -diff
	}
	return diff/c.Ratio <= 0.05
}

// CertStore is the loaded certificates file.
type CertStore struct {
	Certificates []Certificate `json:"certificates"`
	Path         string        `json:"-"`
	LoadedAt     time.Time     `json:"-"`
}

// FindCertificates locates the certificates file: config override,
// beside the executable, then the data directory.
func FindCertificates(cfg Config) string {
	candidates := []string{}
	if cfg.CertificatesPath != "" {
		candidates = append(candidates, cfg.CertificatesPath)
	}
	candidates = append(candidates, filepath.Join(exeDir(), "certificates.json"))
	if dir, err := DataDir(); err == nil {
		candidates = append(candidates, filepath.Join(dir, "certificates.json"))
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return candidates[0] // default location, may not exist yet
}

// LoadCertStore reads the certificates file. A missing file is an
// empty store, not an error: no certificates, no routes.
func LoadCertStore(cfg Config) (*CertStore, error) {
	path := FindCertificates(cfg)
	store := &CertStore{Path: path, LoadedAt: time.Now()}
	data, err := readBoundedFile(path, maxCertificateBytes)
	if errors.Is(err, os.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, store); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", path, err)
	}
	store.Path = path
	return store, nil
}

// Lookup requires the exact measured workload. A certificate for one
// input shape cannot authorise all uses of its kernel.
func (s *CertStore) Lookup(kernel, workload, machineClass string) (Certificate, bool) {
	if kernel == "" || workload == "" || machineClass == "" {
		return Certificate{}, false
	}
	for _, c := range s.Certificates {
		if c.Kernel == kernel && c.Workload == workload && c.MachineClass == machineClass && c.Valid() {
			return c, true
		}
	}
	return Certificate{}, false
}

// Count returns how many certificates are currently valid.
func (s *CertStore) Count() int {
	n := 0
	for _, c := range s.Certificates {
		if c.Valid() {
			n++
		}
	}
	return n
}
