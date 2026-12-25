package main

// The ZChip service: lifecycle, the off switch, the pause loop, the
// status server, the tray, and the background vault scrub of the
// agent's own weights (AGENT.md section 3 — the product protects
// its own brain first).
//
// Behaviour follows ARCHITECTURE.md section 5.4: auto-start's
// companion process; closing the window never quits it; background
// work is capped, preemptible and paused on battery / under load;
// the off switch stops routing and background work immediately
// while the vault stays readable.

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// offState is the persisted off switch (state file in the data
// directory, so the CLI, the tray and the status page all flip the
// same switch).
type offState struct {
	Off bool `json:"off"`
}

func offStatePath() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "state.json"), nil
}

func readOff() bool {
	path, err := offStatePath()
	if err != nil {
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var st offState
	if json.Unmarshal(data, &st) != nil {
		return false
	}
	return st.Off
}

func writeOff(off bool) error {
	path, err := offStatePath()
	if err != nil {
		return err
	}
	data, _ := json.Marshal(offState{Off: off})
	return os.WriteFile(path, data, 0o644)
}

// Service is the running ZChip Auto process.
type Service struct {
	cfg    Config
	certs  *CertStore
	router *Router
	vault  *Vault

	agentPath   string
	agentStatus AgentStatus
	agentModel  *MindModel

	mu      sync.Mutex
	power   PowerState
	loadPct int
	pause   PauseReason

	benchMu sync.Mutex
}

// NewService assembles the service: config, certificates, router,
// vault, and the agent (loaded and verified, or rule fallback).
func NewService(cfg Config) (*Service, error) {
	certs, err := LoadCertStore(cfg)
	if err != nil {
		return nil, err
	}
	cal, err := LoadCalibration()
	if err != nil {
		return nil, err
	}
	router, err := NewRouter(certs, cal)
	if err != nil {
		return nil, err
	}
	s := &Service{
		cfg:    cfg,
		certs:  certs,
		router: router,
		vault:  NewVault(),
		pause:  PauseNone,
	}
	// The agent: zero-config discovery, verify on load. Any failure
	// is rule-fallback mode, stated, never hidden (AGENT.md 3-4).
	s.agentPath = FindAgentWeights(cfg)
	if s.agentPath == "" {
		s.agentStatus = AgentStatus{
			Mode:   ModeRuleFallback,
			Reason: "no agent weights file found; rule-based mode is active",
		}
	} else {
		model, status, err := LoadAgentWeights(s.agentPath)
		if err != nil {
			s.agentStatus = AgentStatus{Mode: ModeRuleFallback, Path: s.agentPath,
				Reason: "weights file could not be parsed: " + err.Error()}
		} else {
			s.agentModel = model
			s.agentStatus = status
		}
		// Dogfooding: the load's verification counts are the first
		// entry in the vault's books.
		s.vault.add(VaultCounters{
			Valid:     int64(s.agentStatus.Valid),
			Detected:  int64(s.agentStatus.Recovered + s.agentStatus.Rejected),
			Recovered: int64(s.agentStatus.Recovered),
			Rejected:  int64(s.agentStatus.Rejected),
		})
	}
	return s, nil
}

// IsOff reads the off switch (file-backed, so CLI flips count too).
func (s *Service) IsOff() bool { return readOff() }

// SetOff flips the off switch.
func (s *Service) SetOff(off bool) {
	if err := writeOff(off); err != nil {
		log.Printf("zchip: writing off switch: %v", err)
	}
}

// PauseState reports the current background pause reason.
func (s *Service) PauseState() PauseReason {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.IsOff() {
		return PauseOff
	}
	return s.pause
}

// runBench runs the benchmark suite once (guarded against overlap)
// and reloads the router's calibration afterwards.
func (s *Service) runBench() {
	if !s.benchMu.TryLock() {
		return
	}
	defer s.benchMu.Unlock()
	results, err := RunBenchmarks()
	if err != nil {
		log.Printf("zchip: benchmark: %v", err)
		return
	}
	for _, r := range results {
		log.Printf("zchip: bench %s: zchip %.3f ms vs %s %.3f ms (win=%v)",
			r.Workload, r.ZChipMs, r.Control, r.ControlMs, r.Win)
	}
	if err := s.router.Reload(s.cfg); err != nil {
		log.Printf("zchip: reloading router after bench: %v", err)
	}
}

// backgroundLoop samples power/load, maintains the pause state, and
// runs the periodic vault scrub of the agent's weights inside the
// idle budget. It never routes anything itself.
func (s *Service) backgroundLoop(ctx context.Context) {
	sampler := newLoadSampler()
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	var lastScrub time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			p := readPower()
			load := sampler.Pct()
			reason := backgroundPause(s.IsOff(), p, load)
			s.mu.Lock()
			s.power, s.loadPct, s.pause = p, load, reason
			s.mu.Unlock()
			if reason != PauseNone {
				continue
			}
			// Idle-budget background work: scrub the agent's own
			// weights first (AGENT.md section 3).
			if s.agentPath != "" &&
				time.Since(lastScrub) > time.Duration(s.cfg.ScrubIntervalSeconds)*time.Second {
				lastScrub = time.Now()
				if c, err := ScrubAgentWeights(s.agentPath); err == nil {
					s.vault.add(c)
					if c.Rejected > 0 {
						log.Printf("zchip: agent weights scrub found %d rejected words; "+
							"agent stays in its current mode and the counters are on the status page", c.Rejected)
					}
				} else {
					log.Printf("zchip: agent weights scrub: %v", err)
				}
			}
		}
	}
}

// Run starts the status server, the background loop and the tray,
// and blocks until Quit or context cancellation.
func (s *Service) Run(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.statusHandler)
	srv := &http.Server{Addr: s.cfg.StatusAddr, Handler: mux}
	ln, err := net.Listen("tcp", s.cfg.StatusAddr)
	if err != nil {
		return err
	}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("zchip: status server: %v", err)
		}
	}()
	log.Printf("zchip: status page at http://%s/ (local only)", s.cfg.StatusAddr)
	log.Printf("zchip: agent mode %s — %s", s.agentStatus.Mode, s.agentStatus.Reason)
	log.Printf("zchip: %d valid certificates; routes require a certificate and a local calibration win",
		s.certs.Count())

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go s.backgroundLoop(ctx)

	quit := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
		case <-quit:
		}
	}()
	startTray(TrayEvents{
		OpenStatus: func() { openStatusPage("http://" + s.cfg.StatusAddr + "/") },
		ToggleOff:  func() { s.SetOff(!s.IsOff()) },
		Quit: func() {
			cancel()
			close(quit)
		},
		IsOff: s.IsOff,
	})
	// On platforms without a tray, startTray returns immediately;
	// the service then runs until the context is cancelled (e.g.
	// Ctrl-C / SIGTERM handled by main).
	<-ctx.Done()
	shutdownCtx, c := context.WithTimeout(context.Background(), 3*time.Second)
	defer c()
	return srv.Shutdown(shutdownCtx)
}
