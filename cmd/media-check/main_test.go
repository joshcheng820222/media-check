package main

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestParseFlags(t *testing.T) {
	var stderr bytes.Buffer

	cfg, err := parseFlags([]string{"-4", "-r", "global,hk", "--json", "--no-color", "--timeout", "12s"}, &stderr)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfg.ipv4Only || cfg.ipv6Only || cfg.region != "global,hk" || !cfg.jsonOut || !cfg.noColor || cfg.timeout != 12*time.Second {
		t.Fatalf("unexpected config: %+v", cfg)
	}

	if _, err := parseFlags([]string{"-4", "-6"}, &stderr); err == nil {
		t.Fatalf("expected error when both -4 and -6 specified")
	}

	if _, err := parseFlags([]string{"--timeout", "0s"}, &stderr); err == nil {
		t.Fatalf("expected error for zero timeout")
	}
}

func TestRunListAndVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer

	if code := run([]string{"--version"}, &stdout, &stderr, nil); code != 0 {
		t.Fatalf("expected exit 0 for --version, got %d", code)
	}
	if !strings.Contains(stdout.String(), "media-check") {
		t.Fatalf("unexpected version output: %q", stdout.String())
	}

	stdout.Reset()
	if code := run([]string{"--list", "--no-color"}, &stdout, &stderr, nil); code != 0 {
		t.Fatalf("expected exit 0 for --list, got %d", code)
	}
	for _, want := range []string{"global", "ai", "Netflix", "DAZN", "OpenAI ChatGPT"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("--list missing %q:\n%s", want, stdout.String())
		}
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"-r", "invalid_group"}, &stdout, &stderr, nil); code != 2 {
		t.Fatalf("expected exit 2 for invalid group, got %d", code)
	}
}
