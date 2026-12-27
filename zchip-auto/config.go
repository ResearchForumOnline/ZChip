package main

// Zero-configuration defaults with an optional config file override.
//
// ZChip Auto is designed to run with no configuration at all: every
// setting has a default, the config file is optional, and no setting
// needs a value from the user before the service can start. There is
// no telemetry setting because there is no telemetry (ARCHITECTURE.md
// sections 3.4 and 5.4: local-only logging, nothing leaves the machine).

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

var errShortBuffer = errors.New("buffer too short for declared word count")

// AppVersion identifies this release.
const AppVersion = "0.2.2-dev"

// Config holds every tunable ZChip Auto exposes. All fields have
// working defaults (see DefaultConfig).
type Config struct {
	// StatusAddr is the loopback address of the local status page.
	StatusAddr string `json:"status_addr"`
	// AgentWeightsPath optionally pins the agent weights file. Empty
	// means zero-config discovery (see agent.go).
	AgentWeightsPath string `json:"agent_weights_path"`
	// CertificatesPath optionally pins the router certificates file.
	// The default search order is user data, executable, embedded.
	CertificatesPath string `json:"certificates_path"`
	// DataDir relocates the per-user data directory. It is honoured
	// from a config.json beside the executable (the bootstrap
	// config, read before the data directory exists) and from the
	// ZCHIP_DATA_DIR environment variable, which wins over both.
	// A data_dir inside the data directory's own config.json does
	// NOT relocate anything — resolution happens before that file
	// is read, and a directory cannot pull itself up by its own
	// bootstraps. See resolveDataDir.
	DataDir string `json:"data_dir"`
	// Portable, honoured from the same bootstrap config, puts the
	// data directory beside the executable (<exe dir>/data)
	// instead of the per-user location. Explicit opt-in only: the
	// default install never writes beside the executable, which is
	// what keeps MSIX (read-only install directory) safe.
	Portable bool `json:"portable"`
	// ScrubIntervalSeconds is how often background vault scrubbing of
	// the agent's own weights runs, inside the idle budget.
	ScrubIntervalSeconds int `json:"scrub_interval_seconds"`
}

// DefaultConfig returns the zero-configuration defaults.
func DefaultConfig() Config {
	return Config{
		StatusAddr:           "127.0.0.1:38114",
		ScrubIntervalSeconds: 900,
	}
}

// The status command and the server must agree on one local address.
// Resolve the conventional localhost alias here without consulting DNS.
func (cfg *Config) normalizeStatusAddr() error {
	addr := cfg.StatusAddr
	if addr == "" {
		addr = DefaultConfig().StatusAddr
	}
	if port, ok := strings.CutPrefix(addr, "localhost:"); ok {
		addr = "127.0.0.1:" + port
	}
	ap, err := netip.ParseAddrPort(addr)
	if err != nil || !ap.Addr().IsLoopback() || ap.Addr().Zone() != "" || ap.Port() == 0 {
		return errors.New("status_addr must be a loopback address and port, e.g. 127.0.0.1:38114 or [::1]:38114")
	}
	cfg.StatusAddr = netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port()).String()
	return nil
}

// dataDirOverride, when non-empty, IS the data directory. It is
// initialised from the ZCHIP_DATA_DIR environment variable and may
// be set directly by the self-test for isolation. An explicit
// override always wins over every other resolution step, and it
// disables legacy-state adoption: an operator who names the
// directory owns its contents.
var dataDirOverride = os.Getenv("ZCHIP_DATA_DIR")

// bootstrapConfig is the relocation subset of Config, read from a
// config.json beside the executable before the data directory is
// resolved. Only these two fields are read there; every other
// setting lives in the data directory's own config.json.
type bootstrapConfig struct {
	DataDir  string `json:"data_dir"`
	Portable bool   `json:"portable"`
}

// loadBootstrapConfig reads the relocation fields from the
// config.json in dir (usually the executable's directory). A
// missing or unparsable file means "no relocation" — the data
// directory's own config load is where parse errors are reported.
func loadBootstrapConfig(dir string) bootstrapConfig {
	var bc bootstrapConfig
	data, err := readBoundedFile(filepath.Join(dir, "config.json"), maxConfigBytes)
	if err != nil {
		return bc
	}
	_ = json.Unmarshal(data, &bc)
	return bc
}

// resolveDataDir applies the data-directory resolution order and
// reports which step won:
//
//  1. "override" — the explicit env/config override (dataDirOverride);
//  2. "config"   — data_dir in the bootstrap config beside the exe;
//  3. "portable" — portable mode: <exe dir>/data (explicit opt-in);
//  4. "default"  — the per-user data directory (defaultDataDir).
//
// Nothing in the default path ever resolves beside the executable:
// an MSIX install directory is read-only, so state written there
// would fail or be silently lost.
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
// Windows %LOCALAPPDATA%\ZChip; Linux $XDG_DATA_HOME/zchip, else
// ~/.local/share/zchip; elsewhere the OS config dir as a fallback.
//
// The Windows path goes through the LOCALAPPDATA environment
// variable on purpose: under MSIX the OS redirects a packaged
// app's writes under %LOCALAPPDATA% into the package's private
// per-user store (LocalCache), which is exactly the virtualisation
// behaviour the Store package relies on. Hard-coding a user path,
// or writing beside the executable, would defeat it.
func defaultDataDir() string {
	switch runtime.GOOS {
	case "windows":
		if lad := os.Getenv("LOCALAPPDATA"); lad != "" {
			return filepath.Join(lad, "ZChip")
		}
	case "linux":
		if x := os.Getenv("XDG_DATA_HOME"); x != "" {
			return filepath.Join(x, "zchip")
		}
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, ".local", "share", "zchip")
		}
	}
	if cfg, err := os.UserConfigDir(); err == nil {
		return filepath.Join(cfg, "ZChip")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".local", "share", "zchip")
	}
	return "ZChip"
}

// legacyStateFiles are the per-user state files earlier builds
// kept in the legacy locations (see adoptLegacyStateFrom).
var legacyStateFiles = []string{"config.json", "state.json", "calibration.json", "decisions.jsonl"}

// adoptMarkerName records that legacy adoption has run for a data
// directory, so it runs exactly once per directory — a state file
// the user later deletes is never resurrected from a legacy copy.
const adoptMarkerName = ".zchip-adopted-v1"

// legacySourceDirs lists the places earlier builds kept state:
// the previous default data directory (os.UserConfigDir()/ZChip —
// %AppData%\ZChip on Windows, ~/.config/ZChip on Linux) and beside
// the executable.
func legacySourceDirs() []string {
	dirs := []string{}
	if cfg, err := os.UserConfigDir(); err == nil {
		dirs = append(dirs, filepath.Join(cfg, "ZChip"))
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
			data, err := readBoundedFile(filepath.Join(src, name), legacyFileLimit(name))
			if err != nil {
				continue
			}
			if err := writeLegacyCopy(dst, data); err != nil {
				continue
			}
			log.Printf("zchip: adopted legacy %s from %s (copied; the original was left in place)", name, src)
			adopted = append(adopted, name)
		}
	}
	_ = writeLegacyCopy(marker, []byte("legacy state adoption ran "+time.Now().Format(time.RFC3339)+"\n"))
	return adopted
}

// DataDir returns ZChip's data directory (created on demand),
// resolved per resolveDataDir. On the first run of a non-override
// resolution it also adopts legacy state (copies; originals kept).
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

// LoadConfig reads the optional config file in the data directory.
// A missing file is not an error: defaults apply.
func LoadConfig() (Config, string, error) {
	cfg := DefaultConfig()
	dir, err := DataDir()
	if err != nil {
		return cfg, "", err
	}
	path := filepath.Join(dir, "config.json")
	data, err := readBoundedFile(path, maxConfigBytes)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, path, nil
	}
	if err != nil {
		return cfg, path, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, path, fmt.Errorf("parsing %s: %w", path, err)
	}
	if err := cfg.normalizeStatusAddr(); err != nil {
		return cfg, path, fmt.Errorf("parsing %s: %w", path, err)
	}
	if cfg.ScrubIntervalSeconds <= 0 {
		cfg.ScrubIntervalSeconds = DefaultConfig().ScrubIntervalSeconds
	}
	return cfg, path, nil
}

// exeDir returns the directory containing the running executable.
func exeDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}
