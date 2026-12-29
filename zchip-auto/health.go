package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// This digest covers the header, scales and packed words, including damage
// that could otherwise change one valid V14 word into another valid word.
const mindSHA = "dff41a443769826f5158cd3b20fd8e3b4a0b2ef673b521a5badb703f8ddda09e"

const calibrationWarning = "Could not read calibration. Routing is disabled. Check access to the calibration file."

type RepairNote struct {
	Text  string `json:"text"`
	Voice string `json:"voice"`
}
type Health struct {
	CertWarning string        `json:"cert_warning,omitempty"`
	Notes       []RepairNote  `json:"repair_notes"`
	Checked     string        `json:"health_checked_at"`
	Problem     string        `json:"health_error"`
	Checking    bool          `json:"check_running"`
	Measuring   bool          `json:"bench_running"`
	BenchError  string        `json:"bench_error"`
	Results     []BenchResult `json:"local_results"`
}

func (h *Health) note(msg string) {
	h.Notes = append(h.Notes, RepairNote{msg, "system"})
	if len(h.Notes) > 10 {
		h.Notes = h.Notes[len(h.Notes)-10:]
	}
}

// Only this private copy is managed by the app. User overrides and legacy
// sidecars are never repaired from a different model.
func managedMindPath() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "bundled-mind-v1.v14"), nil
}

func ensureMind(path string) (string, error) {
	return ensureMindSnapshot(path, nil)
}

// For an unchanged managed file, return the exact bounded snapshot that
// matched the embedded bytes. Repairs and first-time installs still get a
// separate readback. A later check always opens the file again.
func ensureMindSnapshot(path string, snapshot *[]byte) (string, error) {
	if snapshot != nil {
		*snapshot = nil
	}
	if fmt.Sprintf("%x", sha256.Sum256(stockMind)) != mindSHA {
		return "", errors.New("embedded ZChip Mind fingerprint mismatch")
	}
	st, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		staged, e := stagePacked(filepath.Dir(path), ".zchip-mind-*", stockMind)
		if e != nil {
			return "", e
		}
		defer os.Remove(staged)
		// Exclusive creation refuses to replace a file that appeared mid-check.
		if e = os.Link(staged, path); e != nil {
			if verifyPackedCopy(path, stockMind) != nil {
				return "", e
			}
		}
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() || st.Size() > int64(2*len(stockMind)) {
		return "", errors.New("unexpected managed weights file, left untouched")
	}
	current, err := readBoundedFile(path, int64(2*len(stockMind)))
	if err != nil {
		return "", err
	}
	if bytes.Equal(current, stockMind) {
		if snapshot != nil {
			*snapshot = current
		}
		return "", nil
	}
	if err = replacePacked(path, st, current, stockMind); err != nil {
		return "", err
	}
	if err = verifyPackedCopy(path, stockMind); err != nil {
		return "", err
	}
	return "Restored the bundled weights from the verified copy inside ZChip. The previous file is saved beside it as a .bak file.", nil
}

// A corrupt calibration must never grant permission to route. Only reset a
// file whose bytes cannot be parsed. A permissions or I/O failure is reported.
func safeCalibration(h *Health) (*Calibration, error) {
	cal, err := LoadCalibration()
	if err == nil {
		return cal, nil
	}
	dir, e := DataDir()
	if e != nil {
		return nil, e
	}
	path := filepath.Join(dir, "calibration.json")
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() || info.Size() > maxCalibrationBytes {
		return nil, err
	}
	data, e := readBoundedFile(path, maxCalibrationBytes)
	if e != nil {
		return nil, e
	}
	var check Calibration
	if json.Unmarshal(data, &check) == nil {
		return LoadCalibration()
	}
	if e = replacePacked(path, info, data, []byte(`{"wins":{},"workloads":{},"details":{}}`)); e != nil {
		return nil, e
	}
	h.note("Saved the damaged calibration as a backup and cleared local results. Run benchmarks to measure this computer again.")
	return LoadCalibration()
}

// Shared by manual and idle checks. Never run two scans, or benchmark while
// a scan is consuming CPU. Take the lock only for the state transitions.
func (s *Service) beginJob(bench bool) bool {
	if s.IsOff() {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.health.Checking || s.health.Measuring {
		return false
	}
	if bench {
		s.health.Measuring = true
		s.health.BenchError = ""
	} else {
		s.health.Checking = true
	}
	go func() {
		if bench {
			var updates Health
			results, err := runBenchmarks(&updates)
			if err == nil {
				err = s.router.Reload(s.cfg)
				if err != nil {
					s.router.update(&CertStore{}, &Calibration{})
				}
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			for _, n := range updates.Notes {
				s.health.note(n.Text)
			}
			if err != nil {
				s.health.BenchError = err.Error()
			} else {
				s.health.Results = results
				s.health.CertWarning = ""
			}
			s.health.Measuring = false
			return
		}
		s.finishCheck()
	}()
	return true
}

func (s *Service) finishCheck() {
	var msg string
	var err error
	var snapshot []byte
	if s.managed {
		msg, err = ensureMindSnapshot(s.agentPath, &snapshot)
	}
	var counts VaultCounters
	var status AgentStatus
	var model *MindModel
	if err == nil && s.managed {
		if snapshot != nil {
			// Exact equality with the digest-checked reference verifies every
			// byte, including the header, scales and packed words. Reuse a
			// successful full validation of those exact bytes only. The fresh
			// disk read and fingerprint check above are required every time.
			s.mu.Lock()
			known := s.verifiedMind
			s.mu.Unlock()
			if known == nil {
				counts, err = localFileScans.scrubMindSnapshot(s.agentPath, snapshot)
				if err == nil && counts.Detected == 0 && counts.Valid > 0 {
					verified := counts
					s.mu.Lock()
					s.verifiedMind = &verified
					s.mu.Unlock()
				}
			} else {
				counts = *known
			}
		} else {
			counts, err = ScrubAgentWeights(s.agentPath)
		}
		if counts.Rejected > 0 && err == nil {
			err = errors.New("the weights have unrecoverable words. Check your original model file")
		}
	} else if !s.managed {
		model, status, err = LoadAgentWeights(s.agentPath)
		if err != nil {
			status = AgentStatus{Mode: ModeRuleFallback, Path: s.agentPath, Reason: err.Error()}
		} else if status.Mode != ModeModel {
			err = errors.New(status.Reason)
		}
		counts = agentCounts(status)
	}
	s.vault.add(counts)
	var updates Health
	cal, calErr := safeCalibration(&updates)
	certs, certErr := LoadCertStore(s.cfg)
	if certErr != nil {
		certs = &CertStore{}
	}
	if calErr != nil {
		cal = &Calibration{}
	}
	s.router.update(certs, cal)
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.managed {
		s.agentStatus = status
		s.agentModel = model
	}
	if calErr == nil && cal.MachineClass == MachineClass() {
		s.health.Results = cal.Results
	} else {
		s.health.Results = nil
	}
	s.health.CertWarning = ""
	if certErr != nil {
		s.health.CertWarning = "Could not load research records. Routing is disabled. Check your certificate file and run Check now again."
	}
	if calErr != nil {
		s.health.BenchError = calibrationWarning
	} else if s.health.BenchError == calibrationWarning {
		s.health.BenchError = ""
	}
	for _, n := range updates.Notes {
		s.health.note(n.Text)
	}
	if msg != "" {
		s.health.note(msg)
	}
	s.health.Checking = false
	if err != nil {
		s.health.Problem = err.Error()
		return
	}
	s.health.Checked = time.Now().UTC().Format(time.RFC3339)
	s.health.Problem = ""
}
