package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/getsops/sops/v3/decrypt"
)

// decryptMu serializes decryption. The sops age key source reads process
// environment variables, so per-call key overrides must not race with each
// other. Decryption only happens on first mount / secret Get, so serializing
// is cheap.
var decryptMu sync.Mutex

// inferFormat picks a SOPS format from the file extension.
func inferFormat(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".yaml", ".yml":
		return "yaml"
	case ".json":
		return "json"
	case ".env":
		return "dotenv"
	default:
		return "binary"
	}
}

func validateFormat(f string) error {
	switch f {
	case "json", "yaml", "dotenv", "binary":
		return nil
	default:
		return fmt.Errorf("invalid format %q (want json|yaml|dotenv|binary)", f)
	}
}

// decryptSource decrypts a SOPS-encrypted file, inferring the format from the
// extension when empty. When ageKeyFile is non-empty it is used as the *only*
// age identity source for this call (a per-volume / per-secret key); otherwise
// the plugin-wide key from the environment is used. Shared by both drivers.
func decryptSource(source, format, ageKeyFile string) ([]byte, error) {
	if format == "" {
		format = inferFormat(source)
	}
	if err := validateFormat(format); err != nil {
		return nil, err
	}

	decryptMu.Lock()
	defer decryptMu.Unlock()

	if ageKeyFile != "" {
		restore := overrideAgeEnv(ageKeyFile)
		defer restore()
	}
	return decrypt.File(source, format)
}

// overrideAgeEnv points the sops age key source at a specific identity file for
// the duration of one decryption, clearing any inline key, and returns a
// function that restores the previous environment.
func overrideAgeEnv(keyFile string) func() {
	type saved struct {
		key   string
		val   string
		isSet bool
	}
	var prev []saved
	for _, k := range []string{"SOPS_AGE_KEY_FILE", "SOPS_AGE_KEY"} {
		v, ok := os.LookupEnv(k)
		prev = append(prev, saved{k, v, ok})
	}
	os.Setenv("SOPS_AGE_KEY_FILE", keyFile)
	os.Unsetenv("SOPS_AGE_KEY")

	return func() {
		for _, s := range prev {
			if s.isSet {
				os.Setenv(s.key, s.val)
			} else {
				os.Unsetenv(s.key)
			}
		}
	}
}
