package main

// ZChip Server — configuration by file.
//
// The server edition is operator-managed: it runs headless on a
// model-serving host, so its settings live in one JSON file (path
// given by -config, else <data dir>/config.json). Every field has a
// working default; a config file that sets only some fields gets
// defaults for the rest (break-it check B6). A config file that
// exists but does not parse is a hard, named error — the server
// refuses to guess an operator's intent (B7).
//
// There is no telemetry setting because there is no telemetry:
// the status/metrics endpoint binds loopback only and nothing
// leaves the machine (ARCHITECTURE.md sections 3.4, 5.4).

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

var errShortBuffer = errors.New("buffer too short for declared word count")

// ServerVersion is the skeleton version of the server edition. It
// carries no performance claims.
const ServerVersion = "0.1.0-dev"

// ScrubTarget is one packed V14 word-stream file the scrub
// scheduler keeps verified: a raw packed stream whose word count
// the operator declares (the same shape `zchip-auto vault scrub`
// takes). The agent's own weights file is always scrubbed as well;
// it does not need an entry here.
type ScrubTarget struct {
	Path  string `json:"path"`
	Words int    `json:"words"`
}

// Config holds every tunable of the server edition.
type Config struct {
	// StatusAddr is the loopback bind for the status/metrics
	// endpoint. It MUST resolve to a loopback address; the loader
	// refuses anything else (a metrics endpoint for a sovereign
	// local-first product is never LAN-exposed by config accident).
	StatusAddr string `json:"status_addr"`
	// MachineClass names the class certificates are issued
	// against on this host. Certificates for other classes do not
	// route here.
	MachineClass string `json:"machine_class"`
	// AgentWeightsPath optionally pins the agent weights file.
	// Empty means zero-config discovery (see agent.go).
	AgentWeightsPath string `json:"agent_weights_path"`
	// CertificatesPath optionally pins the router certificates
	// file. Empty means beside the executable, then the data dir.
	CertificatesPath string `json:"certificates_path"`
	// CalibrationPath optionally pins the local calibration file.
	// Empty means <data dir>/calibration.json.
	CalibrationPath string `json:"calibration_path"`
	// ScrubIntervalSeconds is the scrub scheduler period: agent
	// weights + configured targets re-verified, certificates and
	// calibration reloaded from disk (the file update channel).
	ScrubIntervalSeconds int `json:"scrub_interval_seconds"`
	// ScrubTargets are packed word-stream files to keep scrubbed.
	ScrubTargets []ScrubTarget `json:"scrub_targets"`
	// LogPath optionally pins the service log file. Empty means
	// <data dir>/server.log. Logs always also go to stderr.
	LogPath string `json:"log_path"`
}

// DefaultConfig returns the shipped defaults.
func DefaultConfig() Config {
	return Config{
		StatusAddr:           "127.0.0.1:38115",
		MachineClass:         "ref-vm-1.5cpu-6gib",
		ScrubIntervalSeconds: 900,
	}
}

// dataDirOverride is set by -data-dir / ZCHIP_SERVER_DATA_DIR and
// wins over every other resolution step. It exists for operators
// (systemd units set it) and for the self-test's isolation. An
// explicit override also disables legacy-state adoption: an
// operator who names the directory owns its contents.
var dataDirOverride string

// bootstrapConfig is the relocation subset of a config file, read
// from a config.json beside the executable before the data
// directory is resolved (the server counterpart of zchip-auto's
// mechanism; the two editions' resolution must not diverge). Only
// these two fields are read there.
type bootstrapConfig struct {
	DataDir  string `json:"data_dir"`
	Portable bool   `json:"portable"`
}

// loadBootstrapConfig reads the relocation fields from the
// config.json in dir. A missing or unparsable file means "no
// relocation"; parse errors in the operator's real config are
// reported by LoadConfig, not here.
func loadBootstrapConfig(dir string) bootstrapConfig {
	var bc bootstrapConfig
	data, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		return bc
	}
	_ = json.Unmarshal(data, &bc)
	return bc
}

// resolveDataDir applies the data-directory resolution order and
// reports which step won:
//
//  1. "override" — -data-dir / ZCHIP_SERVER_DATA_DIR (dataDirOverride);
//  2. "config"   — data_dir in the bootstrap config beside the exe;
//  3. "portable" — portable mode: <exe dir>/data (explicit opt-in);
//  4. "default"  — the per-user data directory (defaultDataDir).
//
// Nothing in the default path ever resolves beside the executable,
// so a read-only install directory (MSIX and friends) is safe.
func resolveDataDir(override string, bc bootstrapConfig, exeDirPath, defaultDir string) (dir, source string) {
	switch {
	case override != "":
		return override, "override"
	case bc.DataDir != "":
		return bc.DataDir, "config"
	case bc.Portable:
		return filepath.Join(exeDirPath, "data"), "portable"
	default:
		return defaultDir, "default"
	}
}

// defaultDataDir is the per-user data directory for this platform:
// Windows %LOCALAPPDATA%\ZChipServer; Linux $XDG_DATA_HOME/
// zchip-server, else ~/.local/share/zchip-server; elsewhere the
// OS config dir as a fallback. Kept separate from the auto
// edition's so the two editions never share a decision log or
// calibration file. The Windows path goes through the
// LOCALAPPDATA environment variable so MSIX virtualisation
// (redirection into the package's private per-user store)
// applies, exactly as in the auto edition.
func defaultDataDir() string {
	switch runtime.GOOS {
	case "windows":
		if lad := os.Getenv("LOCALAPPDATA"); lad != "" {
			return filepath.Join(lad, "ZChipServer")
		}
	case "linux":
		if x := os.Getenv("XDG_DATA_HOME"); x != "" {
			return filepath.Join(x, "zchip-server")
		}
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, ".local", "share", "zchip-server")
		}
	}
	if cfg, err := os.UserConfigDir(); err == nil {
		return filepath.Join(cfg, "ZChipServer")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".local", "share", "zchip-server")
	}
	return "ZChipServer"
}

// legacyStateFiles are the state files earlier builds kept in the
// legacy locations (see adoptLegacyStateFrom). The server has no
// off-switch state file; its log is not adopted (a fresh log in
// the new directory is the honest start).
var legacyStateFiles = []string{"config.json", "calibration.json", "decisions.jsonl"}

// adoptMarkerName records that legacy adoption has run for a data
// directory, so it runs exactly once per directory.
const adoptMarkerName = ".zchip-adopted-v1"

// legacySourceDirs lists the places earlier builds kept state:
// the previous default data directory (os.UserConfigDir()/
// ZChipServer — %AppData%\ZChipServer on Windows, ~/.config/
// ZChipServer on Linux) and beside the executable.
func legacySourceDirs() []string {
	dirs := []string{}
	if cfg, err := os.UserConfigDir(); err == nil {
		dirs = append(dirs, filepath.Join(cfg, "ZChipServer"))
	}
	return append(dirs, exeDir())
}

// adoptLegacyStateFrom copies state files from the legacy source
// directories into dir, on the first run only. Adoption is a COPY,
// never a move: the originals are left exactly where they were,
// and a file that already exists in dir is never overwritten.
// Every adoption is logged. Returns the names adopted.
func adoptLegacyStateFrom(dir string, sources []string) []string {
	marker := filepath.Join(dir, adoptMarkerName)
	if _, err := os.Stat(marker); err == nil {
		return nil
	}
	var adopted []string
	for _, src := range sources {
		if filepath.Clean(src) == filepath.Clean(dir) {
			continue
		}
		for _, name := range legacyStateFiles {
			dst := filepath.Join(dir, name)
			if _, err := os.Stat(dst); err == nil {
				continue
			}
			data, err := os.ReadFile(filepath.Join(src, name))
			if err != nil {
				continue
			}
			if err := os.WriteFile(dst, data, 0o644); err != nil {
				continue
			}
			log.Printf("zchip-server: adopted legacy %s from %s (copied; the original was left in place)", name, src)
			adopted = append(adopted, name)
		}
	}
	_ = os.WriteFile(marker, []byte("legacy state adoption ran "+time.Now().Format(time.RFC3339)+"\n"), 0o644)
	return adopted
}

// DataDir returns ZChip Server's data directory (created on
// demand), resolved per resolveDataDir. On the first run of a
// non-override resolution it also adopts legacy state (copies;
// originals kept).
func DataDir() (string, error) {
	dir, source := resolveDataDir(dataDirOverride, loadBootstrapConfig(exeDir()), exeDir(), defaultDataDir())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if source != "override" {
		adoptLegacyStateFrom(dir, legacySourceDirs())
	}
	return dir, nil
}

// exeDir returns the directory containing the running executable.
func exeDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

// LoadConfig reads the config file at path (empty path = the data
// directory's config.json). A missing file is not an error:
// defaults apply. An unparsable file IS an error, and names the
// file. Missing individual fields fall back to defaults.
func LoadConfig(path string) (Config, string, error) {
	cfg := DefaultConfig()
	if path == "" {
		dir, err := DataDir()
		if err != nil {
			return cfg, "", err
		}
		path = filepath.Join(dir, "config.json")
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, path, nil
	}
	if err != nil {
		return cfg, path, err
	}
	// An empty or whitespace-only file is "no settings", not a
	// parse error (break-it check B6: `touch config.json` is a
	// realistic operator state for a zero-config product).
	if len(bytes.TrimSpace(data)) == 0 {
		return cfg, path, nil
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, path, fmt.Errorf("parsing %s: %w", path, err)
	}
	cfg = cfg.withDefaults()
	if err := cfg.validate(); err != nil {
		return cfg, path, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, path, nil
}

// withDefaults fills empty/invalid fields from DefaultConfig.
func (c Config) withDefaults() Config {
	d := DefaultConfig()
	if c.StatusAddr == "" {
		c.StatusAddr = d.StatusAddr
	}
	if c.MachineClass == "" {
		c.MachineClass = d.MachineClass
	}
	if c.ScrubIntervalSeconds <= 0 {
		c.ScrubIntervalSeconds = d.ScrubIntervalSeconds
	}
	return c
}

// validate enforces the server's two hard config rules: the status
// endpoint binds loopback only, and scrub targets declare a
// positive word count.
func (c Config) validate() error {
	host, _, err := net.SplitHostPort(c.StatusAddr)
	if err != nil {
		return fmt.Errorf("status_addr %q is not host:port: %w", c.StatusAddr, err)
	}
	if host != "" && host != "localhost" {
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			return fmt.Errorf("status_addr %q is not a loopback address; the status/metrics endpoint is loopback-only", c.StatusAddr)
		}
	}
	for _, t := range c.ScrubTargets {
		if t.Words <= 0 {
			return fmt.Errorf("scrub target %q declares words=%d; a positive word count is required", t.Path, t.Words)
		}
	}
	return nil
}

// MachineClassFor returns the machine class routing decisions are
// made against. The shared router code (router.go) calls
// MachineClass(); the server sets this from its config at startup.
var machineClassOverride string

// MachineClass names the class certificates are issued against.
func MachineClass() string {
	if machineClassOverride != "" {
		return machineClassOverride
	}
	return DefaultConfig().MachineClass
}

// LoadCalibrationAt is LoadCalibration with an explicit path (the
// shared router.go reads the data-directory file; the server's
// calibration may be pinned by config). Empty path = data dir.
func LoadCalibrationAt(path string) (*Calibration, error) {
	if path == "" {
		return LoadCalibration()
	}
	cal := &Calibration{Wins: map[string]bool{}, Details: map[string]string{}}
	data, err := os.ReadFile(path)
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
