package ssh

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"ssherif/internal/binpath"
	"ssherif/internal/config"
	"ssherif/internal/credentials"
)

type Builder struct {
	Binary   string
	SelfPath string
	Err      error
}

func NewBuilder(command, cfgPath string) *Builder {
	self, _ := os.Executable()
	if abs, err := filepath.Abs(self); err == nil {
		self = abs
	}
	binary, err := binpath.Resolve(command, filepath.Dir(cfgPath), config.DefaultSSHBinary)
	if err != nil {
		command = strings.TrimSpace(command)
		if command == "" {
			command = config.DefaultSSHBinary
		}
		err = fmt.Errorf("ssh client %q: %w", command, err)
	}
	return &Builder{
		Binary:   binary,
		SelfPath: self,
		Err:      err,
	}
}

func (b *Builder) Command(server config.Server, cfgPath string) (*exec.Cmd, error) {
	if b == nil || b.Binary == "" {
		return nil, fmt.Errorf("ssh client is unavailable; check settings.sshBinary")
	}

	args := make([]string, 0, 8)
	port := server.EffectivePort()
	if port != config.DefaultSSHPort {
		args = append(args, "-p", strconv.Itoa(port))
	}
	if strings.TrimSpace(server.KeyPath) != "" {
		keyPath, err := ExpandPath(server.KeyPath, filepath.Dir(cfgPath))
		if err != nil {
			return nil, err
		}
		args = append(args, "-i", keyPath, "-o", "IdentitiesOnly=yes")
	}
	args = append(args, server.Target())

	cmd := exec.Command(b.Binary, args...)

	if strings.TrimSpace(server.PasswordRef) != "" {
		env := map[string]string{
			credentials.AskpassEnv:   "1",
			credentials.SecretRefEnv: server.PasswordRef,
			"SSH_ASKPASS":            b.SelfPath,
			"SSH_ASKPASS_REQUIRE":    "force",
		}
		if os.Getenv("DISPLAY") == "" {
			env["DISPLAY"] = ":0"
		}
		cmd.Env = mergeEnv(os.Environ(), env)
	}

	return cmd, nil
}

func ExpandPath(path, baseDir string) (string, error) {
	return binpath.Expand(path, baseDir)
}

func mergeEnv(base []string, values map[string]string) []string {
	out := make([]string, 0, len(base)+len(values))
	for _, entry := range base {
		key, _, ok := strings.Cut(entry, "=")
		if ok {
			if _, replace := values[key]; replace {
				continue
			}
		}
		out = append(out, entry)
	}
	for key, value := range values {
		out = append(out, key+"="+value)
	}
	return out
}
