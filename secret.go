package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/docker/go-plugins-helpers/secrets"
)

// secretDriver implements the Docker (Swarm) secretprovider interface. On each
// task, the daemon calls Get with the secret's name and labels; we decrypt the
// referenced SOPS file and return the plaintext, which the daemon mounts at
// /run/secrets/<name> (tmpfs) inside the service task.
//
// The source file is resolved from, in order:
//   - the "source" label (absolute path), or
//   - <baseDir>/<SecretName>.
//
// Optional labels: "format" overrides extension-based detection; "age_key_file"
// selects a per-secret age identity file instead of the plugin-wide key.
type secretDriver struct {
	baseDir string
}

func newSecretDriver(baseDir string) *secretDriver {
	return &secretDriver{baseDir: baseDir}
}

func (d *secretDriver) Get(req secrets.Request) secrets.Response {
	source := req.SecretLabels["source"]
	if source == "" {
		source = filepath.Join(d.baseDir, req.SecretName)
	}
	if !filepath.IsAbs(source) {
		return secrets.Response{Err: fmt.Sprintf("secret source %q must be an absolute path", source)}
	}
	if _, err := os.Stat(source); err != nil {
		return secrets.Response{Err: fmt.Sprintf("secret source %q not accessible: %v", source, err)}
	}

	ageKeyFile := req.SecretLabels["age_key_file"]
	if ageKeyFile != "" && !filepath.IsAbs(ageKeyFile) {
		return secrets.Response{Err: fmt.Sprintf("age_key_file %q must be an absolute path", ageKeyFile)}
	}

	plaintext, err := decryptSource(source, req.SecretLabels["format"], ageKeyFile)
	if err != nil {
		return secrets.Response{Err: fmt.Sprintf("decrypt %q: %v", source, err)}
	}
	return secrets.Response{Value: plaintext}
}
