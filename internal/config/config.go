package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	Version                 = 1
	DefaultProbeMode        = "tcp"
	DefaultProbeTimeoutMS   = 1500
	DefaultProbeConcurrency = 8
	DefaultSSHPort          = 22
	DefaultSessionMode      = SessionModeAuto
	DefaultSessionSocket    = "ssherif"
	DefaultSSHBinary        = "ssh"
	DefaultTmuxBinary       = "tmux"
	DefaultKeyStyle         = KeyStyleCtrl
	DefaultTypeToSearch     = TypeToSearchAuto
	DefaultAIKeyRef         = "ai:api-key"
)

const (
	SessionModeAuto   = "auto"
	SessionModeTmux   = "tmux"
	SessionModeSingle = "single"
)

const (
	KeyStyleCtrl   = "ctrl"
	KeyStyleSingle = "single"
)

const (
	TypeToSearchAuto = "auto"
	TypeToSearchOn   = "on"
	TypeToSearchOff  = "off"
)

type Config struct {
	Version     int          `json:"version"`
	Settings    Settings     `json:"settings,omitempty"`
	Credentials []Credential `json:"credentials,omitempty"`
	Servers     []Server     `json:"servers,omitempty"`
	Groups      []Group      `json:"groups"`
}

// Credential is a reusable, named username/password pair. The password itself
// lives in the OS keychain; PasswordRef points at it.
type Credential struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Username    string `json:"username"`
	PasswordRef string `json:"passwordRef,omitempty"`
}

type Settings struct {
	ProbeMode             string `json:"probeMode,omitempty"`
	ProbeTimeoutMS        int    `json:"probeTimeoutMs,omitempty"`
	ProbeConcurrency      int    `json:"probeConcurrency,omitempty"`
	SessionMode           string `json:"sessionMode,omitempty"`
	SessionSocket         string `json:"sessionSocket,omitempty"`
	SSHBinary             string `json:"sshBinary,omitempty"`
	TmuxBinary            string `json:"tmuxBinary,omitempty"`
	KeyStyle              string `json:"keyStyle,omitempty"`
	TypeToSearch          string `json:"typeToSearch,omitempty"`
	AIBaseURL             string `json:"aiBaseUrl,omitempty"`
	AIModel               string `json:"aiModel,omitempty"`
	AIKeyRef              string `json:"aiKeyRef,omitempty"`
	AIAutoApproveReadOnly bool   `json:"aiAutoApproveReadOnly,omitempty"`
	AIAuditLog            bool   `json:"aiAuditLog"`
}

// UnmarshalJSON defaults aiAuditLog to true when the field is omitted from an
// older config, while preserving an explicit false.
func (s *Settings) UnmarshalJSON(data []byte) error {
	type settingsAlias Settings
	decoded := settingsAlias{AIAuditLog: true}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*s = Settings(decoded)
	return nil
}

// TypeToSearchEnabled reports whether typing a printable character in browse
// mode should start a search. Auto enables it for the Ctrl key style and
// disables it for single-key shortcuts; single-key style always keeps letters
// as actions.
func (s Settings) TypeToSearchEnabled() bool {
	if s.KeyStyle == KeyStyleSingle {
		return false
	}
	return s.TypeToSearch != TypeToSearchOff
}

type Group struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Tags      []string `json:"tags,omitempty"`
	Servers   []Server `json:"servers,omitempty"`
	Subgroups []Group  `json:"subgroups,omitempty"`
}

type Server struct {
	ID           string   `json:"id"`
	DisplayName  string   `json:"displayName"`
	Host         string   `json:"host"`
	Port         int      `json:"port"`
	Username     string   `json:"username"`
	KeyPath      string   `json:"keyPath,omitempty"`
	PasswordRef  string   `json:"passwordRef,omitempty"`
	CredentialID string   `json:"credentialId,omitempty"`
	Description  string   `json:"description,omitempty"`
	Tags         []string `json:"tags,omitempty"`
}

func (s Server) EffectivePort() int {
	if s.Port == 0 {
		return DefaultSSHPort
	}
	return s.Port
}

func (s Server) Target() string {
	if strings.TrimSpace(s.Username) == "" {
		return s.Host
	}
	return s.Username + "@" + s.Host
}

func New() *Config {
	return &Config{
		Version: Version,
		Settings: Settings{
			ProbeMode:        DefaultProbeMode,
			ProbeTimeoutMS:   DefaultProbeTimeoutMS,
			ProbeConcurrency: DefaultProbeConcurrency,
			SessionMode:      DefaultSessionMode,
			SessionSocket:    DefaultSessionSocket,
			KeyStyle:         DefaultKeyStyle,
			TypeToSearch:     DefaultTypeToSearch,
			AIKeyRef:         DefaultAIKeyRef,
			AIAuditLog:       true,
		},
		Credentials: []Credential{},
		Servers:     []Server{},
		Groups:      []Group{},
	}
}

const (
	configDirName       = "ssherif"
	legacyConfigDirName = "ys-ssh"
	configEnv           = "SSHERIF_CONFIG"
	legacyConfigEnv     = "YS_SSH_CONFIG"
)

func DefaultPath() (string, error) {
	return configPath(configDirName)
}

func legacyPath() (string, error) {
	return configPath(legacyConfigDirName)
}

func configPath(dirName string) (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate user config directory: %w", err)
	}
	return filepath.Join(dir, dirName, "config.json"), nil
}

func ResolvePath(flagPath string) (string, error) {
	if strings.TrimSpace(flagPath) != "" {
		return filepath.Abs(flagPath)
	}
	if env := strings.TrimSpace(os.Getenv(configEnv)); env != "" {
		return filepath.Abs(env)
	}
	if env := strings.TrimSpace(os.Getenv(legacyConfigEnv)); env != "" {
		return filepath.Abs(env)
	}
	return resolveDefaultPath()
}

// resolveDefaultPath prefers the new config location but transparently
// migrates a config left behind under the legacy directory name.
func resolveDefaultPath() (string, error) {
	path, err := DefaultPath()
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	old, err := legacyPath()
	if err != nil || old == path {
		return path, nil
	}
	data, err := os.ReadFile(old)
	if err != nil {
		return path, nil
	}
	if err := writeFileAtomic(path, data); err != nil {
		return old, nil
	}
	_ = os.Remove(old)
	return path, nil
}

// Load reads the config at path, creating a default config when it does not
// exist. The returned bool reports whether a new file was created.
func Load(path string) (*Config, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		cfg := New()
		if err := cfg.Save(path); err != nil {
			return nil, false, err
		}
		return cfg, true, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read config: %w", err)
	}
	if strings.TrimSpace(string(data)) == "" {
		cfg := New()
		if err := cfg.Save(path); err != nil {
			return nil, false, err
		}
		return cfg, true, nil
	}

	cfg, changed, err := parse(data)
	if err != nil {
		return nil, false, fmt.Errorf("%w (%s)", err, path)
	}
	if changed {
		if err := cfg.Save(path); err != nil {
			return nil, false, err
		}
	}
	return cfg, false, nil
}

// Parse decodes, normalizes, and validates config JSON without reading or
// writing any files.
func Parse(data []byte) (*Config, error) {
	cfg, _, err := parse(data)
	return cfg, err
}

func parse(data []byte) (*Config, bool, error) {
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, false, fmt.Errorf("parse config: %w", err)
	}
	changed, err := cfg.Normalize()
	if err != nil {
		return nil, false, fmt.Errorf("normalize config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, false, fmt.Errorf("validate config: %w", err)
	}
	return &cfg, changed, nil
}

// Encode renders the config in the canonical on-disk JSON format.
func Encode(c *Config) ([]byte, error) {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode config: %w", err)
	}
	return append(data, '\n'), nil
}

func (c *Config) Save(path string) error {
	data, err := Encode(c)
	if err != nil {
		return err
	}
	if err := writeFileAtomic(path, data); err != nil {
		return fmt.Errorf("save config: %w", err)
	}
	return nil
}

// WriteAtomic writes data to path with the same permissions and atomic replace
// semantics used for config saves.
func WriteAtomic(path string, data []byte) error {
	return writeFileAtomic(path, data)
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".ssherif-config-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if err := tmp.Chmod(0o600); err != nil && runtime.GOOS != "windows" {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	if err := os.Rename(tmpName, path); err != nil {
		if runtime.GOOS != "windows" {
			return err
		}
		// Windows cannot always rename over an existing file.
		if removeErr := os.Remove(path); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			return err
		}
		return os.Rename(tmpName, path)
	}
	return nil
}

func (c *Config) Clone() *Config {
	data, err := json.Marshal(c)
	if err != nil {
		panic(fmt.Sprintf("config clone: %v", err))
	}
	var out Config
	if err := json.Unmarshal(data, &out); err != nil {
		panic(fmt.Sprintf("config clone: %v", err))
	}
	return &out
}
