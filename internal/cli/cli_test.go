package cli

import (
	"bufio"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"clash-speedtest/internal/clash"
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

func TestRunCurrentHonorsTimeout(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.toml")
	config := `
[clash]
controller = "http://127.0.0.1:9090"
proxy = "http://127.0.0.1:1"

[score]
connectivity_weight = 0.45
latency_weight = 0.30
throughput_weight = 0.20
stability_weight = 0.05

[[targets]]
name = "slow"
kind = "http"
url = "http://10.255.255.1/"
timeout = "5s"
weight = 1.0
expect_status = [200]
`
	if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	var stdout, stderr bytes.Buffer
	start := time.Now()
	code := Run([]string{"current", "--config", configPath, "--timeout", "1ns"}, strings.NewReader(""), &stdout, &stderr)
	if code == 0 {
		t.Fatalf("expected timeout exit, stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("timeout took too long: %s", elapsed)
	}
	if !strings.Contains(stderr.String(), "deadline") && !strings.Contains(stderr.String(), "timeout") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestControllerHintMatchesPlatform(t *testing.T) {
	hint := controllerHint()
	if runtime.GOOS == "windows" {
		if strings.Contains(hint, "unix://") {
			t.Fatalf("windows hint should not mention unix socket: %q", hint)
		}
		if !strings.Contains(hint, "External Controller") {
			t.Fatalf("windows hint should mention External Controller: %q", hint)
		}
		return
	}
	if !strings.Contains(hint, "9090") || !strings.Contains(hint, "unix://") {
		t.Fatalf("hint = %q", hint)
	}
}

func TestConfirmDefaultsToYes(t *testing.T) {
	var stdout bytes.Buffer
	ok, err := confirm(strings.NewReader("\n"), &stdout, "Continue?")
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if !ok {
		t.Fatalf("expected default yes")
	}
}

func TestConfirmRejectsNo(t *testing.T) {
	var stdout bytes.Buffer
	ok, err := confirm(strings.NewReader("n\n"), &stdout, "Continue?")
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if ok {
		t.Fatalf("expected no")
	}
}

func TestRunNoArgsStartsInteractiveMode(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{}, strings.NewReader(""), &stdout, &stderr)
	if code == 0 {
		t.Fatalf("expected non-zero without detectable local Clash in test environment")
	}
	if !strings.Contains(stdout.String(), "Detecting Clash Verge") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestSelectThenConfirmCanShareBufferedInput(t *testing.T) {
	reader := bufio.NewReader(strings.NewReader("1\nn\n"))
	var stdout bytes.Buffer
	group, err := selectGroup(reader, &stdout, []clash.Group{{Name: "Tuic", Now: "a", Options: []string{"a", "b"}}})
	if err != nil {
		t.Fatalf("selectGroup: %v", err)
	}
	if group != "Tuic" {
		t.Fatalf("group = %q", group)
	}
	ok, err := confirm(reader, &stdout, "Continue?")
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if ok {
		t.Fatalf("expected no")
	}
}

func TestSelectGroupCanCancelWithQ(t *testing.T) {
	reader := bufio.NewReader(strings.NewReader("q\n"))
	var stdout bytes.Buffer
	_, err := selectGroup(reader, &stdout, []clash.Group{{Name: "Tuic", Now: "a", Options: []string{"a"}}})
	if !errors.Is(err, errCanceled) {
		t.Fatalf("err = %v", err)
	}
}

func TestSelectGroupDoesNotShowCurrentUsageSummary(t *testing.T) {
	reader := bufio.NewReader(strings.NewReader("q\n"))
	var stdout bytes.Buffer
	_, err := selectGroup(reader, &stdout, []clash.Group{
		{Name: "Tuic", Now: "Canada", Options: []string{"Canada", "Turkey"}},
		{Name: "ChatGPT", Now: "Tuic", Options: []string{"Tuic", "US"}},
	})
	if !errors.Is(err, errCanceled) {
		t.Fatalf("err = %v", err)
	}
	out := stdout.String()
	if strings.Contains(out, "Current proxy group usage") || strings.Contains(out, "Actual traffic depends on Clash rules") {
		t.Fatalf("current usage summary should not be shown: %q", out)
	}
	if !strings.Contains(out, "Available proxy groups:") {
		t.Fatalf("group list should still be shown: %q", out)
	}
}

func TestReviewNodesFiltersAndStartsFilteredList(t *testing.T) {
	reader := bufio.NewReader(strings.NewReader("/新加坡 美国\n\n"))
	var stdout bytes.Buffer
	nodes, filter, ok, err := reviewNodes(reader, &stdout, "AnyTLS", []string{"日本", "新加坡-a", "美国-b"}, 2)
	if err != nil {
		t.Fatalf("reviewNodes: %v", err)
	}
	if !ok {
		t.Fatalf("expected ok")
	}
	if filter != "新加坡 美国" {
		t.Fatalf("filter = %q", filter)
	}
	want := []string{"新加坡-a", "美国-b"}
	if strings.Join(nodes, "\n") != strings.Join(want, "\n") {
		t.Fatalf("nodes = %#v, want %#v", nodes, want)
	}
	out := stdout.String()
	if !strings.Contains(out, `Filter: 新加坡 OR 美国`) {
		t.Fatalf("stdout = %q", out)
	}
	if !strings.Contains(out, "Step 2/3: Choose nodes to test") || !strings.Contains(out, "Enter       Start testing selected nodes") {
		t.Fatalf("stdout = %q", out)
	}
}

func TestReviewNodesCanCancel(t *testing.T) {
	reader := bufio.NewReader(strings.NewReader("q\n"))
	var stdout bytes.Buffer
	_, _, ok, err := reviewNodes(reader, &stdout, "AnyTLS", []string{"a"}, 10)
	if err != nil {
		t.Fatalf("reviewNodes: %v", err)
	}
	if ok {
		t.Fatalf("expected cancel")
	}
}

func TestWritePostResultsDoesNotOfferSwitching(t *testing.T) {
	var stdout bytes.Buffer
	writePostResultsNote(&stdout)
	out := stdout.String()
	if strings.Contains(out, "Switch") || strings.Contains(out, "switch") {
		t.Fatalf("switching should not be offered: %q", out)
	}
	if !strings.Contains(out, "verify node quality") {
		t.Fatalf("stdout = %q", out)
	}
}

func TestTestConfirmationPromptShowsStepThree(t *testing.T) {
	got := testConfirmationPrompt("AnyTLS", 3, "新加坡 美国")
	for _, want := range []string{"Step 3/3: Start test", "Group: AnyTLS", "Selected nodes: 3", "Filter: 新加坡 OR 美国", "Start test?"} {
		if !strings.Contains(got, want) {
			t.Fatalf("prompt = %q, missing %q", got, want)
		}
	}
	if strings.Contains(got, "Switch") || strings.Contains(got, "switch") {
		t.Fatalf("prompt should describe testing, not switching: %q", got)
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
