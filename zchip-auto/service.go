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
	"runtime"
	"sync"
	"time"
)

// offState is the persisted off switch (state file in the data
// directory, so the CLI, the tray and the status page all flip the
// same switch).
type offState struct {
	// A missing or null switch cannot safely be interpreted as "on".
	Off *bool `json:"off"`
}

func offStatePath() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "state.json"), nil
}

func readOff() bool {
	off, _ := loadOff()
	return off
}

// Only a missing file means first run. If state is damaged, pause
// until the user explicitly saves a new choice from the tray or CLI.
func loadOff() (bool, error) {
	path, err := offStatePath()
	if err != nil {
		return true, err
	}
	data, err := readBoundedFile(path, maxStateBytes)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return true, err
	}
	var st offState
	if json.Unmarshal(data, &st) != nil || st.Off == nil {
		return true, errors.New("invalid switch in state.json")
	}
	return *st.Off, nil
}

func writeOff(off bool) error {
	path, err := offStatePath()
	if err != nil {
		return err
	}
	data, err := json.Marshal(offState{Off: &off})
	if err != nil {
		return err
	}
	return writeStateFile(path, data)
}

// Service is the running ZChip Auto process.
type Service struct {
	cfg    Config
	certs  *CertStore
	router *Router
	vault  *Vault
	models *modelWatch

	agentPath   string
	agentStatus AgentStatus
	agentModel  *MindModel
	guide       *mindGuide

	mu           sync.Mutex
	power        PowerState
	loadPct      int
	previousLoad int

	verifiedMind *VaultCounters // Protected by mu, only for the exact verified embedded bytes.
	managed      bool
	health       Health
	openMonitor  bool
	profile      string
}

// NewService assembles the service: config, certificates, router,
// vault, and the agent (loaded and verified, or rule fallback).
func NewService(cfg Config) (*Service, error) {
	if err := cfg.normalizeStatusAddr(); err != nil {
		return nil, err
	}
	var health Health
	certs, err := LoadCertStore(cfg)
	if err != nil {
		certs = &CertStore{}
		health.CertWarning = "Could not load research records. Routing is disabled. Check your certificate file and run Check now again."
	}
	cal, err := safeCalibration(&health)
	if err != nil {
		cal = &Calibration{}
		health.BenchError = calibrationWarning
	}
	router, err := NewRouter(certs, cal)
	if err != nil {
		return nil, err
	}
	if cal.MachineClass == MachineClass() {
		health.Results = cal.Results
	}
	s := &Service{health: health,
		loadPct: -1, previousLoad: -1,
		profile: currentProfile(),
		cfg:     cfg,
		certs:   certs,
		router:  router,
		vault:   NewVault(),
	}
	// The agent: zero-config discovery, verify on load. Any failure
	// is rule-fallback mode, stated, never hidden (AGENT.md 3-4).
	s.agentPath = FindAgentWeights(cfg)
	if s.agentPath == "" {
		s.managed = true
		s.agentPath, err = managedMindPath()
		if err != nil {
			return nil, err
		}
		msg, e := ensureMind(s.agentPath)
		if e != nil {
			s.health.Problem = "Cannot verify the managed file. " + e.Error()
		}
		if msg != "" {
			s.health.note(msg)
		}
	}
	{
		var model *MindModel
		var status AgentStatus
		if s.managed {
			model, status, err = loadBundledMind(s.agentPath)
		} else {
			model, status, err = LoadAgentWeights(s.agentPath)
		}
		if err != nil {
			s.agentStatus = AgentStatus{Mode: ModeRuleFallback, Path: s.agentPath,
				Reason: "weights file could not be parsed: " + err.Error()}
		} else {
			s.agentModel = model
			if s.managed && model != nil {
				s.guide = newMindGuide(model)
			}
			s.agentStatus = status
		}
		// Dogfooding: the load's verification counts are the first
		// entry in the vault's books.
		if s.agentStatus.Mode == ModeModel && s.health.Problem == "" {
			s.health.Checked = time.Now().UTC().Format(time.RFC3339)
		} else if s.health.Problem == "" {
			s.health.Problem = s.agentStatus.Reason
		}
		s.vault.add(agentCounts(s.agentStatus))
	}
	s.initRecovery()
	return s, nil
}

func agentCounts(st AgentStatus) VaultCounters {
	split := CodebookCounters{Valid: int64(st.Valid), Detected: int64(st.Recovered + st.Rejected), Recovered: int64(st.Recovered), Rejected: int64(st.Rejected)}
	return VaultCounters{Files: 1, Valid: split.Valid, Detected: split.Detected, Recovered: split.Recovered, Rejected: split.Rejected, ByCodebook: [2]CodebookCounters{split, {}}}
}

// IsOff reads the off switch (file-backed, so CLI flips count too).
func (s *Service) IsOff() bool { return readOff() }

// SetOff flips the off switch.
func (s *Service) SetOff(off bool) error {
	if err := writeOff(off); err != nil {
		log.Printf("zchip: writing off switch: %v", err)
		return err
	}
	if off {
		s.models.stop()
	} else {
		s.models.request(false)
	}
	return nil
}

// Preserve the last valid reading when the OS briefly cannot supply
// a sample. A gap is neither evidence of idle time nor a new busy sample.
func (s *Service) recordLoad(p PowerState, load int) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadPct >= 0 && s.loadPct <= 100 {
		s.previousLoad = s.loadPct
	}
	s.power, s.loadPct = p, load
	return s.previousLoad
}

// Check for recent user input only when the periodic scrub is due.
// Other hosts have no input probe. Their power and CPU rules still apply.
func (s *Service) guideCheckDue(elapsed time.Duration, idle func() bool) bool {
	return elapsed >= time.Duration(s.cfg.ScrubIntervalSeconds)*time.Second &&
		(runtime.GOOS != "windows" || idle())
}

// backgroundLoop samples power/load, maintains the pause state, and
// runs the periodic vault scrub of the agent's weights inside the
// idle budget. It never routes anything itself.
func (s *Service) backgroundLoop(ctx context.Context) {
	sampler := newLoadSampler()
	_ = sampler.Pct() // Establish a baseline before the first two-second tick.
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	lastScrub := time.Now()
	wasOff := s.IsOff()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			p := readPower()
			load := sampler.Pct()
			off := s.IsOff()
			// Publish this tick before waking a watcher on re-enable.
			previous := s.recordLoad(p, load)
			if off {
				s.models.stop()
			} else if wasOff {
				s.models.request(false)
			}
			wasOff = off
			reason := backgroundPause(off, p, previous, load)
			if reason != PauseNone {
				continue
			}
			if s.guideCheckDue(time.Since(lastScrub), modelPCIdle) && s.beginJob(false) {
				lastScrub = time.Now()
			}
		}
	}
}

var errMonitorRunning = errors.New("a matching ZChip monitor is already running")

// Reserve the validated loopback address before opening or repairing the
// managed model. Reopening Auto must not start a second check or change the
// active session. A port collision alone never authorizes opening a page.
func prepareMonitor(cfg Config, open bool) (*Service, net.Listener, error) {
	if err := cfg.normalizeStatusAddr(); err != nil {
		return nil, nil, err
	}
	ln, err := net.Listen("tcp", cfg.StatusAddr)
	if err != nil {
		// A first launch can take longer than the CLI probe deadline while
		// verifying the model. Wait for this one local response, never poll.
		if open && existingMonitorWithin(cfg.StatusAddr, 5*time.Second) {
			return nil, nil, errMonitorRunning
		}
		return nil, nil, err
	}
	svc, err := NewService(cfg)
	if err != nil {
		ln.Close()
		return nil, nil, err
	}
	svc.openMonitor = open
	return svc, ln, nil
}

// Run starts the status server, the background loop and the tray,
// and blocks until Quit or context cancellation.
func (s *Service) Run(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.cfg.StatusAddr)
	if err != nil {
		return err
	}
	return s.runOn(ctx, ln)
}

// The HTTP server takes ownership of this listener.
func (s *Service) runOn(ctx context.Context, ln net.Listener) error {
	srv := &http.Server{
		Addr: s.cfg.StatusAddr, Handler: http.HandlerFunc(s.statusHandler),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second,
	}
	// A request queued during startup can refresh custom model status as
	// soon as Serve accepts it. Log a consistent snapshot.
	s.mu.Lock()
	agent := s.agentStatus
	s.mu.Unlock()
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("zchip: status server: %v", err)
		}
	}()
	log.Printf("zchip: status page at http://%s/ (local only)", s.cfg.StatusAddr)
	log.Printf("zchip: agent mode %s — %s", agent.Mode, agent.Reason)
	log.Printf("zchip: %d valid certificates; routes require a certificate and a local calibration win",
		s.certs.Count())

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go s.backgroundLoop(ctx)
	modelsDone := make(chan struct{})
	go func() { defer close(modelsDone); s.models.run(ctx, s.IsOff) }()

	if s.openMonitor {
		openStatusPage("http://" + s.cfg.StatusAddr + "/")
	}
	startTray(ctx, TrayEvents{
		OpenStatus: func() { openStatusPage("http://" + s.cfg.StatusAddr + "/") },
		ToggleOff:  func() { s.SetOff(!s.IsOff()) },
		Quit:       cancel,
		IsOff:      s.IsOff,
	})
	// On platforms without a tray, startTray returns immediately;
	// the service then runs until the context is cancelled (e.g.
	// Ctrl-C / SIGTERM handled by main).
	<-ctx.Done()
	shutdownCtx, c := context.WithTimeout(context.Background(), 3*time.Second)
	defer c()
	err := srv.Shutdown(shutdownCtx)
	// Wait for a cancelled stage to close and remove its partial file.
	<-modelsDone
	return err
}
