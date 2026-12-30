package main

// The headless server service.
//
// Shape: no tray, no window, no interactive surface. The service
// loads its config, the agent weights (or honestly reports rule
// fallback), the certificate store and the local calibration; then
// it runs a scrub scheduler — every interval the agent's own
// weights and the configured vault targets are re-verified, and
// certificates/calibration are reloaded from disk, which is how
// the file update channel (ARCHITECTURE.md section 3.6) delivers
// and revokes routes on a server. The router answers decisions
// through the status endpoint's /api/route. Shutdown is graceful:
// SIGTERM/SIGINT finish the in-flight scrub cycle, close the HTTP
// listener, and exit 0.

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Service is the running server.
type Service struct {
	cfg     Config
	cfgPath string
	log     *log.Logger

	mu           sync.Mutex
	startedAt    time.Time
	vault        *Vault
	router       *Router
	agent        AgentStatus
	agentPath    string
	agentMod     time.Time
	certsValid   int
	certsTotal   int
	scrubCycles  int64
	lastScrubAt  time.Time
	lastScrubErr string
	stopped      bool
}

// NewService loads everything the service needs and fails cleanly
// (named error, no partial start) when a file an operator supplied
// is malformed — a corrupt certificates file must never silently
// become "no certificates" (break-it check B3).
func NewService(cfg Config, cfgPath string, logger *log.Logger) (*Service, error) {
	cfg = cfg.withDefaults()
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	s := &Service{cfg: cfg, cfgPath: cfgPath, log: logger, startedAt: time.Now(), vault: NewVault()}
	if err := s.reloadStores(); err != nil {
		return nil, err
	}
	s.refreshAgent(true)
	return s, nil
}

// reloadStores (re)loads certificates and calibration from disk
// and rebuilds the router on top of the same decision log.
func (s *Service) reloadStores() error {
	autoCfg := Config{CertificatesPath: s.cfg.CertificatesPath, AgentWeightsPath: s.cfg.AgentWeightsPath}
	certs, err := LoadCertStore(autoCfg)
	if err != nil {
		return fmt.Errorf("loading certificates: %w", err)
	}
	cal, err := LoadCalibrationAt(s.cfg.CalibrationPath)
	if err != nil {
		return fmt.Errorf("loading calibration: %w", err)
	}
	dir, err := DataDir()
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.router == nil {
		s.router = &Router{machineClass: s.cfg.MachineClass, logPath: filepath.Join(dir, "decisions.jsonl")}
	}
	// Preserve routing counters and recent decisions across scheduled reloads.
	s.router.mu.Lock()
	s.router.certs, s.router.cal = certs, cal
	s.router.mu.Unlock()
	s.certsValid = certs.Count()
	s.certsTotal = len(certs.Certificates)
	return nil
}

// refreshAgent verifies the agent weights when the file has
// appeared or changed since the last check. Verification failure
// is a designed state (rule fallback with the reason on the status
// endpoint), never a crash.
func (s *Service) refreshAgent(first bool) {
	autoCfg := Config{AgentWeightsPath: s.cfg.AgentWeightsPath}
	path := FindAgentWeights(autoCfg)
	s.mu.Lock()
	knownPath, knownMod := s.agentPath, s.agentMod
	s.mu.Unlock()
	if path == "" {
		s.mu.Lock()
		s.agent = AgentStatus{Mode: ModeRuleFallback, Reason: "no agent weights file found (zero-config discovery); rule mode"}
		s.agentPath, s.agentMod = "", time.Time{}
		s.mu.Unlock()
		return
	}
	st, err := os.Stat(path)
	if err != nil {
		return
	}
	if !first && path == knownPath && st.ModTime().Equal(knownMod) {
		return
	}
	_, status, lerr := readAgentWeights(path, false)
	s.mu.Lock()
	s.agent = status
	s.agentPath = path
	s.agentMod = st.ModTime()
	s.mu.Unlock()
	if lerr != nil {
		s.log.Printf("agent: %s: %v", path, lerr)
	} else {
		s.log.Printf("agent: %s -> mode=%s valid=%d recovered=%d rejected=%d (%s)",
			path, status.Mode, status.Valid, status.Recovered, status.Rejected, status.Reason)
	}
}

// scrubCycle runs one scheduler cycle: verify the agent's own
// weights, scrub configured packed-stream targets, refresh the
// agent if its file changed, reload certificates/calibration.
// Errors are recorded on the status snapshot, never fatal — a
// scrub target vanishing mid-run is an operator event, not a
// reason to kill an always-on service.
func (s *Service) scrubCycle() {
	var cycleErr string
	// Agent weights first: the product protects its own brain
	// first (AGENT.md section 3).
	s.refreshAgent(false)
	s.mu.Lock()
	agentPath := s.agentPath
	s.mu.Unlock()
	if agentPath != "" {
		if c, err := ScrubAgentWeights(agentPath); err != nil {
			cycleErr = err.Error()
		} else {
			s.vault.add(c)
		}
	}
	for _, t := range s.cfg.ScrubTargets {
		if c, err := ScrubPackedFile(t.Path, t.Words); err != nil {
			if cycleErr == "" {
				cycleErr = fmt.Sprintf("scrub target %s: %v", t.Path, err)
			}
			s.log.Printf("scrub: target %s: %v", t.Path, err)
		} else {
			s.vault.add(c)
		}
	}
	if err := s.reloadStores(); err != nil {
		// A certificates file that went bad mid-run is logged and
		// the previous store keeps serving; the failure is on the
		// status page, not hidden. (Startup is stricter: B3.)
		s.log.Printf("scrub: reloading stores: %v", err)
		if cycleErr == "" {
			cycleErr = err.Error()
		}
	}
	s.mu.Lock()
	s.scrubCycles++
	s.lastScrubAt = time.Now()
	s.lastScrubErr = cycleErr
	s.mu.Unlock()
}

// Run serves until ctx is cancelled, then shuts down gracefully.
func (s *Service) Run(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/metrics", s.handleMetrics)
	mux.HandleFunc("/api/route", s.handleRoute)
	mux.HandleFunc("/api/scrub", s.handleScrubNow)
	ln, err := net.Listen("tcp", s.cfg.StatusAddr)
	if err != nil {
		return fmt.Errorf("binding status endpoint %s: %w", s.cfg.StatusAddr, err)
	}
	srv := &http.Server{Handler: s.localHandler(mux), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()
	s.log.Printf("zchip-server %s listening on http://%s (loopback only) machine_class=%s config=%s",
		ServerVersion, s.cfg.StatusAddr, s.cfg.MachineClass, s.cfgPath)
	s.log.Printf("certificates: %d valid of %d on disk; agent mode=%s", s.certsValid, s.certsTotal, s.agent.Mode)

	// Scrub scheduler: one cycle immediately, then on the ticker.
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.scrubCycle()
		t := time.NewTicker(time.Duration(s.cfg.ScrubIntervalSeconds) * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				s.scrubCycle()
			}
		}
	}()

	err = srv.Serve(ln)
	<-done
	s.mu.Lock()
	s.stopped = true
	s.mu.Unlock()
	if err == http.ErrServerClosed {
		s.log.Printf("zchip-server: graceful shutdown complete")
		return nil
	}
	return err
}

// openLog opens the service log: the configured file (or the data
// directory default) plus stderr, so systemd and operators both
// see the same lines.
func openLog(cfg Config) (*log.Logger, io.Closer, error) {
	path := cfg.LogPath
	if path == "" {
		dir, err := DataDir()
		if err != nil {
			return nil, nil, err
		}
		path = filepath.Join(dir, "server.log")
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, nil, fmt.Errorf("opening log %s: %w", path, err)
	}
	return log.New(io.MultiWriter(f, os.Stderr), "", log.LstdFlags), f, nil
}
