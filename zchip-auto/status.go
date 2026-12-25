package main

// The local status page (ARCHITECTURE.md sections 5.4 and 3.4):
// loopback only, shows in plain language what is routed, what was
// measured on this machine, what fell back and why, the vault
// counters, the agent's mode, and the pause state — plus the off
// switch. Nothing on this page is sent anywhere; it is served to
// the user's own browser on the user's own machine.

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"time"
)

// StatusSnapshot is the JSON form of everything the page shows.
type StatusSnapshot struct {
	Version          string        `json:"version"`
	Off              bool          `json:"off"`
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
	routed, fellBack, recent := s.router.Stats()
	agent := s.agentStatus
	agent.Path = s.agentPath
	return StatusSnapshot{
		Version:          AppVersion,
		Off:              s.IsOff(),
		Pause:            string(s.PauseState()),
		OnBattery:        s.power.OnBattery,
		BatteryPct:       s.power.BatteryPct,
		LoadPct:          s.loadPct,
		Certificates:     s.certs.Count(),
		CertificatesPath: s.certs.Path,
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
	if r.URL.Path == "/api/status" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(s.snapshot())
		return
	}
	if r.URL.Path == "/api/off" && r.Method == http.MethodPost {
		s.SetOff(true)
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if r.URL.Path == "/api/on" && r.Method == http.MethodPost {
		s.SetOff(false)
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if r.URL.Path == "/api/bench" && r.Method == http.MethodPost {
		go s.runBench()
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	snap := s.snapshot()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<title>ZChip status</title>
<style>body{font-family:system-ui,sans-serif;max-width:44em;margin:2em auto;padding:0 1em}
table{border-collapse:collapse}td,th{border:1px solid #999;padding:.3em .7em;text-align:left}
.off{color:#b00}.on{color:#070}</style></head><body>
<h1>ZChip</h1>
<p>Version %s &middot; machine class %s</p>
<h2>Switch</h2>
`, html.EscapeString(snap.Version), html.EscapeString(MachineClass()))
	if snap.Off {
		fmt.Fprintf(w, `<p class="off"><strong>ZChip is OFF.</strong> Routing and background work are stopped. The vault stays readable.</p>
<form method="post" action="/api/on"><button>Turn ZChip on</button></form>`)
	} else {
		fmt.Fprintf(w, `<p class="on"><strong>ZChip is on.</strong></p>
<form method="post" action="/api/off"><button>Turn ZChip off</button></form>`)
	}
	fmt.Fprintf(w, `
<h2>Background work</h2>
<p>Pause state: <strong>%s</strong> &middot; on battery: %v (battery %d%%) &middot; load: %d%%</p>
<h2>Routing</h2>
<p>Valid certificates: <strong>%d</strong> (file: %s)<br>
Routed operations: %d &middot; fell back to the normal path: %d</p>
<p>With no certificate and no local calibration win, everything falls back — that is the router contract working.</p>
<form method="post" action="/api/bench"><button>Run benchmark on this machine</button></form>
<h2>V14 vault</h2>
<table><tr><th>Valid words</th><th>Detected</th><th>Recovered</th><th>Rejected</th><th>Files scrubbed</th></tr>
<tr><td>%d</td><td>%d</td><td>%d</td><td>%d</td><td>%d</td></tr></table>
<h2>Embedded agent</h2>
<p>Mode: <strong>%s</strong> — %s</p>
<p>Tensors: %d &middot; values: %d &middot; words valid %d, recovered %d, rejected %d</p>
<h2>Recent routing decisions</h2>
<table><tr><th>Time</th><th>Kernel</th><th>Workload</th><th>Routed</th><th>Reason</th></tr>
`,
		html.EscapeString(snap.Pause), snap.OnBattery, snap.BatteryPct, snap.LoadPct,
		snap.Certificates, html.EscapeString(snap.CertificatesPath),
		snap.Routed, snap.FellBack,
		snap.Vault.Valid, snap.Vault.Detected, snap.Vault.Recovered, snap.Vault.Rejected, snap.Vault.Files,
		html.EscapeString(string(snap.Agent.Mode)), html.EscapeString(snap.Agent.Reason),
		snap.Agent.Tensors, snap.Agent.Values, snap.Agent.Valid, snap.Agent.Recovered, snap.Agent.Rejected,
	)
	for _, d := range snap.Decisions {
		fmt.Fprintf(w, "<tr><td>%s</td><td>%s</td><td>%s</td><td>%v</td><td>%s</td></tr>\n",
			d.Time.Format(time.TimeOnly), html.EscapeString(d.Kernel),
			html.EscapeString(d.Workload), d.Routed, html.EscapeString(d.Reason))
	}
	fmt.Fprintf(w, `</table>
<p><small>%s</small></p>
</body></html>`, html.EscapeString(snap.Note))
}
