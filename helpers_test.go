package main

import "testing"

func TestInferFormat(t *testing.T) {
	cases := map[string]string{
		"secrets.enc.yaml": "yaml",
		"secrets.yml":      "yaml",
		"config.json":      "json",
		"app.env":          "dotenv",
		"blob.txt":         "binary",
		"noext":            "binary",
	}
	for in, want := range cases {
		if got := inferFormat(in); got != want {
			t.Errorf("inferFormat(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDefaultFilename(t *testing.T) {
	cases := map[string]string{
		"/etc/secrets/db.enc.yaml":       "db.yaml",
		"/etc/secrets/db.sops.json":      "db.json",
		"/etc/secrets/app.encrypted.env": "app.env",
		"/etc/secrets/plain.yaml":        "plain.yaml",
	}
	for in, want := range cases {
		if got := defaultFilename(in); got != want {
			t.Errorf("defaultFilename(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseBool(t *testing.T) {
	if !parseBool("yes", false) {
		t.Error("yes should be true")
	}
	if parseBool("off", true) {
		t.Error("off should be false")
	}
	if !parseBool("garbage", true) {
		t.Error("garbage should fall back to default true")
	}
}
