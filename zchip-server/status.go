package main

// The loopback status/metrics endpoint.
//
// JSON-first (a server has no status *page*; operators and tooling
// consume this): /api/status is the full snapshot, /api/metrics is
// the same counters in Prometheus text shape, /healthz is the
// liveness probe, /api/route answers one router decision, and
// /api/scrub triggers a scrub cycle on demand. Loopback only —
// enforced at config load (validate) and by the bind address.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Local monitoring tools do not send browser headers. When a browser
// supplies them, accept only requests from the server's own origin.
func (s *Service) localHandler(next http.Handler) http.Handler {
	host := strings.TrimSuffix(s.cfg.StatusAddr, ":80")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		origin := r.Header.Get("Origin")
		site := r.Header.Get("Sec-Fetch-Site")
		if (r.Host != host && r.Host != s.cfg.StatusAddr) ||
			(origin != "" && origin != "http://"+host) ||
			(site != "" && site != "same-origin" && site != "none") {
			http.Error(w, "local requests only", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// snapshot is the /api/status document.
type snapshot struct {
	Version       string        `json:"version"`
	Edition       string        `json:"edition"`
	StartedAt     time.Time     `json:"started_at"`
	UptimeSeconds float64       `json:"uptime_seconds"`
	MachineClass  string        `json:"machine_class"`
	ConfigPath    string        `json:"config_path"`
	Certificates  certSnapshot  `json:"certificates"`
	Agent         AgentStatus   `json:"agent"`
	Vault         VaultCounters `json:"vault"`
	Scrub         scrubSnapshot `json:"scrub"`
	Router        routerSnap    `json:"router"`
}

type certSnapshot struct {
	Valid int `json:"valid"`
	Total int `json:"total"`
}

type scrubSnapshot struct {
	Cycles    int64     `json:"cycles"`
	LastRun   time.Time `json:"last_run,omitempty"`
	LastError string    `json:"last_error,omitempty"`
	IntervalS int       `json:"interval_seconds"`
	Targets   int       `json:"configured_targets"`
}

type routerSnap struct {
	Routed   int64      `json:"routed"`
	FellBack int64      `json:"fell_back"`
	Recent   []Decision `json:"recent,omitempty"`
}

func (s *Service) takeSnapshot() snapshot {
	s.mu.Lock()
	router := s.router
	snap := snapshot{
		Version:       ServerVersion,
		Edition:       "ZChip Auto — Server",
		StartedAt:     s.startedAt,
		UptimeSeconds: time.Since(s.startedAt).Seconds(),
		MachineClass:  s.cfg.MachineClass,
		ConfigPath:    s.cfgPath,
		Certificates:  certSnapshot{Valid: s.certsValid, Total: s.certsTotal},
		Agent:         s.agent,
		Scrub: scrubSnapshot{
			Cycles:    s.scrubCycles,
			LastRun:   s.lastScrubAt,
			LastError: s.lastScrubErr,
			IntervalS: s.cfg.ScrubIntervalSeconds,
			Targets:   len(s.cfg.ScrubTargets),
		},
	}
	s.mu.Unlock()
	snap.Vault = s.vault.Counters()
	if router != nil {
		routed, fellBack, recent := router.Stats()
		snap.Router = routerSnap{Routed: routed, FellBack: fellBack, Recent: recent}
	}
	return snap
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func (s *Service) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	_, _ = w.Write([]byte("ok\n"))
}

func (s *Service) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, s.takeSnapshot())
}

// handleMetrics renders the counters in Prometheus text format.
// Names are stable; values are the same numbers /api/status shows.
func (s *Service) handleMetrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	snap := s.takeSnapshot()
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	lines := []string{
		"# HELP zchip_uptime_seconds Time since the service started.",
		"# TYPE zchip_uptime_seconds gauge",
		fmt.Sprintf("zchip_uptime_seconds %.0f", snap.UptimeSeconds),
		"# HELP zchip_certificates_valid Certificates currently authorising routes.",
		"# TYPE zchip_certificates_valid gauge",
		fmt.Sprintf("zchip_certificates_valid %d", snap.Certificates.Valid),
		"# HELP zchip_vault_words Words checked by the vault scrub, by outcome.",
		"# TYPE zchip_vault_words counter",
		fmt.Sprintf("zchip_vault_words{outcome=\"valid\"} %d", snap.Vault.Valid),
		fmt.Sprintf("zchip_vault_words{outcome=\"detected\"} %d", snap.Vault.Detected),
		fmt.Sprintf("zchip_vault_words{outcome=\"recovered\"} %d", snap.Vault.Recovered),
		fmt.Sprintf("zchip_vault_words{outcome=\"rejected\"} %d", snap.Vault.Rejected),
		"# HELP zchip_scrub_cycles_total Completed scrub scheduler cycles.",
		"# TYPE zchip_scrub_cycles_total counter",
		fmt.Sprintf("zchip_scrub_cycles_total %d", snap.Scrub.Cycles),
		"# HELP zchip_router_decisions_total Router decisions, by outcome.",
		"# TYPE zchip_router_decisions_total counter",
		fmt.Sprintf("zchip_router_decisions_total{outcome=\"routed\"} %d", snap.Router.Routed),
		fmt.Sprintf("zchip_router_decisions_total{outcome=\"fell_back\"} %d", snap.Router.FellBack),
		"# HELP zchip_agent_words Agent weights words, by verification outcome.",
		"# TYPE zchip_agent_words gauge",
		fmt.Sprintf("zchip_agent_words{outcome=\"valid\"} %d", snap.Agent.Valid),
		fmt.Sprintf("zchip_agent_words{outcome=\"recovered\"} %d", snap.Agent.Recovered),
		fmt.Sprintf("zchip_agent_words{outcome=\"rejected\"} %d", snap.Agent.Rejected),
	}
	for _, l := range lines {
		_, _ = w.Write([]byte(l + "\n"))
	}
}

// handleRoute answers one routing decision: the router as a
// service. GET /api/route?kernel=zdot&workload=... — the decision
// and its reason, logged locally like every decision.
func (s *Service) handleRoute(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	kernel := r.URL.Query().Get("kernel")
	workload := r.URL.Query().Get("workload")
	if kernel == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "kernel query parameter is required"})
		return
	}
	s.mu.Lock()
	router := s.router
	s.mu.Unlock()
	if router == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "router not initialised"})
		return
	}
	writeJSON(w, http.StatusOK, router.Decide(kernel, workload))
}

// handleScrubNow triggers one scrub cycle synchronously and
// returns the post-cycle snapshot's scrub section.
func (s *Service) handleScrubNow(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.scrubCycle()
	writeJSON(w, http.StatusOK, s.takeSnapshot().Scrub)
}
