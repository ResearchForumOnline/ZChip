package main

// Router certificates (ARCHITECTURE.md section 6, the performance
// contract). A certificate is the only thing that can make a workload
// routable: it records a kernel, the workload shape it was measured
// on, the two medians (ZMath kernel vs best classical control), the
// machine, the date, and the protocol item the measurement descends
// from.
//
// A local store, even an empty one, overrides the bundled measurements.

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
// BACKPORT (25 Dec 2026, from the server edition's break-it pass,
// BREAK.md check B4a): the stated Ratio must also agree with the
// certificate's own medians — ControlMedianMs / KernelMedianMs —
// within 5%. A certificate whose headline ratio contradicts its
// own recorded measurements is internally inconsistent and never
// authorises a route, however it got into the file. (The auto
// edition originally checked ratio > 1 only; zchip-server shipped
// with the cross-check, and the two editions must not diverge.)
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

// An explicitly configured file must be readable. Otherwise prefer the
// per-user store, then deployed files, and finally the bundled record.
func certificateData(cfg Config) ([]byte, string, error) {
	if cfg.CertificatesPath != "" {
		data, err := readBoundedFile(cfg.CertificatesPath, maxCertificateBytes)
		return data, cfg.CertificatesPath, err
	}
	dir, err := DataDir()
	if err != nil {
		return nil, "", err
	}
	dirs := []string{dir}
	if exe, err := os.Executable(); err == nil && filepath.IsAbs(exe) {
		dirs = append(dirs, filepath.Dir(exe))
	}
	for _, dir := range dirs {
		path := filepath.Join(dir, "certificates.json")
		data, err := readBoundedFile(path, maxCertificateBytes)
		if !errors.Is(err, os.ErrNotExist) {
			return data, path, err
		}
	}
	return stockCertificates, "embedded:certificates.json", nil
}

// LoadCertStore never overwrites local records.
func LoadCertStore(cfg Config) (*CertStore, error) {
	data, path, err := certificateData(cfg)
	if err != nil {
		return nil, err
	}
	store := &CertStore{LoadedAt: time.Now()}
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
