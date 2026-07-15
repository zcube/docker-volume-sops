package main

import (
	"os"
	"strings"
	"testing"
)

// TestDecryptWithPerVolumeAgeKey exercises per-volume/per-secret age key
// selection: the correct identity file decrypts, a different one fails, and the
// process environment is restored afterwards. Skipped when the local fixtures
// (created by examples/setup-demo.sh and age-keygen) are absent, e.g. in CI.
func TestDecryptWithPerVolumeAgeKey(t *testing.T) {
	const (
		enc      = "examples/db.enc.yaml"     // encrypted to examples/age.txt's recipient
		rightKey = "examples/age.txt"         // the matching identity
		wrongKey = "examples/perkey/keyA.txt" // an unrelated identity
	)
	for _, f := range []string{enc, rightKey, wrongKey} {
		if _, err := os.Stat(f); err != nil {
			t.Skipf("fixture %s missing: %v", f, err)
		}
	}

	os.Unsetenv("SOPS_AGE_KEY")
	os.Unsetenv("SOPS_AGE_KEY_FILE")

	// Correct per-volume key decrypts.
	pt, err := decryptSource(enc, "yaml", rightKey)
	if err != nil {
		t.Fatalf("decrypt with correct key failed: %v", err)
	}
	if !strings.Contains(string(pt), "db.internal") {
		t.Fatalf("unexpected plaintext: %q", pt)
	}

	// A different key cannot decrypt it (isolation).
	if _, err := decryptSource(enc, "yaml", wrongKey); err == nil {
		t.Fatal("decrypt with wrong key unexpectedly succeeded")
	}

	// The env override must not leak.
	if _, ok := os.LookupEnv("SOPS_AGE_KEY_FILE"); ok {
		t.Fatal("SOPS_AGE_KEY_FILE leaked after decryption")
	}
}
