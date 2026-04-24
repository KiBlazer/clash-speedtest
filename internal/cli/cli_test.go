package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunRejectsUnknownCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"unknown"}, strings.NewReader(""), &stdout, &stderr)
	if code == 0 {
		t.Fatalf("expected non-zero exit code")
	}
	if !strings.Contains(stderr.String(), "unknown command") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunConfigPathPrintsDefaultPath(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"config", "path"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), ".config/clash-speedtest/config.toml") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestRunHelpPrintsCommands(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"--help"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
	for _, want := range []string{"current", "group", "groups", "config"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("stdout = %q, want %q", stdout.String(), want)
		}
	}
}

func TestRunTargetsList(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"targets", "list"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "openai") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestReorderGroupArgsAllowsFlagsAfterGroupName(t *testing.T) {
	got := reorderGroupArgs([]string{"Tuic", "--controller", "unix:///tmp/verge.sock", "--proxy=http://127.0.0.1:7897", "--json"})
	want := []string{"--controller", "unix:///tmp/verge.sock", "--proxy=http://127.0.0.1:7897", "--json", "Tuic"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}
