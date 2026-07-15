package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/getsops/sops/v3/decrypt"
)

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
// extension when it is empty. Shared by the volume and secret drivers.
func decryptSource(source, format string) ([]byte, error) {
	if format == "" {
		format = inferFormat(source)
	}
	if err := validateFormat(format); err != nil {
		return nil, err
	}
	return decrypt.File(source, format)
}
