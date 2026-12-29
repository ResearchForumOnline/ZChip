package main

// The local status page (ARCHITECTURE.md sections 5.4 and 3.4):
// loopback only, shows in plain language what is routed, what was
// measured on this machine, what fell back and why, the vault
// counters, the agent's mode, and the pause state — plus the off
// switch. Nothing on this page is sent anywhere; it is served to
// the user's own browser on the user's own machine.

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"
)

// StatusSnapshot is the JSON form of everything the page shows.
type StatusSnapshot struct {
	Health
	Models           modelReport   `json:"model_recovery"`
	CertificatesList []Certificate `json:"certificates_list"`
	Version          string        `json:"version"`
	ManagedMind      bool          `json:"managed_mind"`
	Off              bool          `json:"off"`
	SwitchWarning    string        `json:"switch_warning,omitempty"`
	Pause            string        `json:"background_pause"`
	OnBattery        bool          `json:"on_battery"`
	BatteryPct       int           `json:"battery_pct"`
	LoadPct          int           `json:"load_pct"`
	Certificates     int           `json:"certificates_valid"`
	CertificatesPath string        `json:"certificates_path"`
	Routed           int64         `json:"routed"`
	FellBack         int64         `json:"fell_back"`
	Vault            VaultCounters `json:"vault"`
	Agent            AgentStatus   `json:"agent"`
	Decisions        []Decision    `json:"recent_decisions"`
	Note             string        `json:"note"`
}

func (s *Service) snapshot() StatusSnapshot {
	return s.readStatus(true)
}

// Guide answers use current counters, health and switch state. Only the
// dashboard needs full decision, certificate and model inventory lists.
func (s *Service) readStatus(details bool) StatusSnapshot {
	routed, fellBack, recent, certs := s.router.status(details)
	off, err := loadOff()
	var warning string
	if err != nil {
		warning = "Could not read the saved switch. ZChip is paused until you save a new choice."
	}
	s.mu.Lock()
	agent := s.agentStatus
	managed := s.managed
	agent.Path = s.agentPath
	power, previous, load := s.power, s.previousLoad, s.loadPct
	health := s.health
	health.Notes = append([]RepairNote(nil), health.Notes...)
	s.mu.Unlock()
	var valid []Certificate
	var models modelReport
	if details {
		models = s.models.snapshot()
	}
	count := 0
	for _, cert := range certs.Certificates {
		if cert.Valid() {
			count++
			if details {
				valid = append(valid, cert)
			}
		}
	}
	return StatusSnapshot{Health: health, CertificatesList: valid,
		Version:          AppVersion,
		Models:           models,
		ManagedMind:      managed,
		Off:              off,
		SwitchWarning:    warning,
		Pause:            string(backgroundPause(off, power, previous, load)),
		OnBattery:        power.OnBattery,
		BatteryPct:       power.BatteryPct,
		LoadPct:          load,
		Certificates:     count,
		CertificatesPath: certs.Path,
		Routed:           routed,
		FellBack:         fellBack,
		Vault:            s.vault.Counters(),
		Agent:            agent,
		Decisions:        recent,
		Note: "Local only. ZChip uploads nothing. Speed routes exist only where a " +
			"certificate and a local calibration win both exist (ARCHITECTURE.md section 4).",
	}
}

func (s *Service) statusHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; script-src 'sha256-"+monitorHash+"'; connect-src 'self'; style-src 'unsafe-inline'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	// Only serve the address we opened. A browser can omit the default port.
	host := strings.TrimSuffix(s.cfg.StatusAddr, ":80")
	if r.Host != host && r.Host != s.cfg.StatusAddr {
		http.Error(w, "invalid dashboard host", http.StatusForbidden)
		return
	}
	// A CLI request belongs to exactly one data directory. Browser requests
	// originate from this monitor and use the normal same-origin checks.
	if p := r.Header.Get(profileHeader); p != "" && p != s.profile {
		http.Error(w, "different ZChip data directory", http.StatusConflict)
		return
	}
	switch r.URL.Path {
	case "/", "/api/status", "/zchip.png":
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if r.URL.Path == "/zchip.png" {
			w.Header().Set("Content-Type", "image/png")
			w.Write(monitorLogo)
			return
		}
		if r.URL.Path == "/api/status" {
			w.Header().Set(profileHeader, s.profile)
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(s.snapshot())
			return
		}
	case "/api/on", "/api/off", "/api/bench", "/api/check", "/api/models", "/api/ask", "/api/route":
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		site := r.Header.Get("Sec-Fetch-Site")
		if r.Header.Get("Origin") != "http://"+host || (site != "" && site != "same-origin") {
			http.Error(w, "use the local dashboard to make changes", http.StatusForbidden)
			return
		}
		if r.URL.Path == "/api/route" {
			var req struct {
				Kernel   string `json:"kernel"`
				Workload string `json:"workload"`
			}
			raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
			if err != nil || json.Unmarshal(raw, &req) != nil || len(req.Kernel) > 128 || len(req.Workload) > 1024 || strings.TrimSpace(req.Kernel) == "" || strings.TrimSpace(req.Workload) == "" {
				http.Error(w, "Expected a kernel and workload.", http.StatusBadRequest)
				return
			}
			if err := s.router.Reload(s.cfg); err != nil {
				s.router.update(&CertStore{}, &Calibration{})
			}
			d := s.router.Decide(req.Kernel, req.Workload)
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(d)
			return
		}
		if r.URL.Path == "/api/ask" {
			var input struct {
				Question string `json:"question"`
				Topic    string `json:"topic"`
			}
			raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1024))
			if err != nil || json.Unmarshal(raw, &input) != nil || len(input.Question) > 180 || len(input.Topic) > 24 || (strings.TrimSpace(input.Question) == "") == (strings.TrimSpace(input.Topic) == "") {
				http.Error(w, "Choose a topic or ask one short question (up to 180 bytes).", http.StatusBadRequest)
				return
			}
			var answer AskAnswer
			if input.Topic != "" {
				answer = s.explainTopic(input.Topic)
			} else {
				answer = s.ask(input.Question)
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(answer)
			return
		}
		if r.URL.Path == "/api/models" {
			if s.IsOff() {
				http.Error(w, "Turn ZChip on to check models.", http.StatusConflict)
				return
			}
			switch s.modelPause() {
			case PauseUnknown:
				http.Error(w, "Waiting for a CPU reading. The automatic check is still scheduled.", http.StatusConflict)
				return
			case PauseBattery:
				http.Error(w, "Connect AC power to check models.", http.StatusConflict)
				return
			case PauseNone:
				// A manual request bypasses inactivity, never power or CPU checks.
			default:
				http.Error(w, "Wait for benchmarks to finish and CPU use to settle before checking models.", http.StatusConflict)
				return
			}
			if !s.models.request(true) {
				http.Error(w, "Model checks are paused, unavailable or already running.", http.StatusConflict)
				return
			}
			w.WriteHeader(http.StatusAccepted)
			return
		}
		if r.URL.Path == "/api/bench" || r.URL.Path == "/api/check" {
			if !s.beginJob(r.URL.Path == "/api/bench") {
				http.Error(w, "ZChip is off or another check is in progress.", http.StatusConflict)
				return
			}
		} else if err := s.SetOff(r.URL.Path == "/api/off"); err != nil {
			http.Error(w, "Could not save the switch. Check access to the ZChip data folder.", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	default:
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(monitorHTML)
}

//go:embed zchip.png
var monitorLogo []byte

//go:embed monitor.html
var monitorHTML []byte

// Browsers normalize CRLF in inline script text before enforcing CSP.
var monitorHash = func() string {
	_, tail, _ := bytes.Cut(monitorHTML, []byte("<script>"))
	js, _, _ := bytes.Cut(tail, []byte("</script>"))
	digest := sha256.Sum256(bytes.ReplaceAll(js, []byte("\r\n"), []byte("\n")))
	return base64.StdEncoding.EncodeToString(digest[:])
}()

// Compare the resolved local data directory without transmitting the path.
// This separates instances on a shared port. It is not authentication.
const profileHeader = "X-ZChip-Profile"

func currentProfile() string {
	dir, err := DataDir()
	if err != nil {
		return ""
	}
	path, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	digest := sha256.Sum256([]byte(path))
	return base64.RawURLEncoding.EncodeToString(digest[:])
}

func matchesProfile(r *http.Response) bool {
	p := r.Header.Get(profileHeader)
	return p != "" && p == currentProfile()
}

func existingMonitor(addr string) bool {
	return existingMonitorWithin(addr, time.Second)
}

func existingMonitorWithin(addr string, timeout time.Duration) bool {
	client := http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := client.Get("http://" + addr + "/api/status")
	if err != nil {
		return false
	}
	defer r.Body.Close()
	var s StatusSnapshot
	return r.StatusCode == 200 && matchesProfile(r) && json.NewDecoder(io.LimitReader(r.Body, 16<<20)).Decode(&s) == nil && s.Version == AppVersion && s.Agent.Mode != ""
}
