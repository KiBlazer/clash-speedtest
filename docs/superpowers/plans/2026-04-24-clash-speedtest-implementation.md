# clash-speedtest Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a Go CLI that measures Clash Verge proxy nodes for AI programming workflows, supports current-node tests, group traversal, interactive group selection, TOML config, table output, and JSON output.

**Architecture:** Use a small command package for argument parsing and orchestration, with focused internal packages for configuration, Clash Controller access, measurement, scoring, and output. Network-facing code is isolated behind interfaces so tests can use local HTTP servers and mock Clash APIs.

**Tech Stack:** Go 1.22, standard library, `github.com/BurntSushi/toml` for TOML, `golang.org/x/term` for TTY detection.

---

## File Structure

- `go.mod`: module definition and dependencies.
- `main.go`: process entrypoint that calls `internal/cli.Run`.
- `internal/cli/cli.go`: command parsing, flag merging, command dispatch.
- `internal/cli/cli_test.go`: CLI command behavior and error coverage.
- `internal/config/config.go`: defaults, TOML load/write, validation, CLI override merge.
- `internal/config/config_test.go`: TOML parsing, defaults, validation, and init behavior.
- `internal/clash/client.go`: Clash External Controller HTTP client.
- `internal/clash/client_test.go`: mock Controller tests for listing, selection, switching, and auth header.
- `internal/measure/measure.go`: proxied HTTP client construction and target execution.
- `internal/measure/measure_test.go`: local HTTP server tests for HTTP and download targets.
- `internal/score/score.go`: score calculation and result sorting.
- `internal/score/score_test.go`: score weighting and failure penalty tests.
- `internal/output/output.go`: terminal table and JSON rendering.
- `internal/output/output_test.go`: stable table and JSON output tests.
- `internal/app/app.go`: high-level workflows for current, groups, and group tests.
- `internal/app/app_test.go`: workflow tests using fake Clash and fake measurer.

## Task 1: Go Module and CLI Skeleton

**Files:**
- Create: `go.mod`
- Create: `main.go`
- Create: `internal/cli/cli.go`
- Create: `internal/cli/cli_test.go`

- [ ] **Step 1: Write the failing CLI tests**

Create `internal/cli/cli_test.go` with tests for unknown commands, `config path`, and `--help`:

```go
package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunRejectsUnknownCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"unknown"}, &stdout, &stderr)
	if code == 0 {
		t.Fatalf("expected non-zero exit code")
	}
	if !strings.Contains(stderr.String(), "unknown command") {
		t.Fatalf("stderr = %q, want unknown command", stderr.String())
	}
}

func TestRunConfigPathPrintsDefaultPath(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"config", "path"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), ".config/clash-speedtest/config.toml") {
		t.Fatalf("stdout = %q, want default config path", stdout.String())
	}
}

func TestRunHelpPrintsCommands(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"--help"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
	for _, want := range []string{"current", "group", "groups", "config"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("stdout = %q, want %q", stdout.String(), want)
		}
	}
}
```

- [ ] **Step 2: Run the tests and verify they fail**

Run:

```bash
go test ./internal/cli
```

Expected: FAIL because no Go module or CLI package exists.

- [ ] **Step 3: Add the minimal module and CLI skeleton**

Create `go.mod`:

```go
module clash-speedtest

go 1.22
```

Create `main.go`:

```go
package main

import (
	"os"

	"clash-speedtest/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
```

Create `internal/cli/cli.go`:

```go
package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func Run(args []string, stdout io.Writer, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		printHelp(stdout)
		return 0
	}

	switch args[0] {
	case "config":
		return runConfig(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n", args[0])
		printHelp(stderr)
		return 2
	}
}

func runConfig(args []string, stdout io.Writer, stderr io.Writer) int {
	if len(args) == 1 && args[0] == "path" {
		fmt.Fprintln(stdout, defaultConfigPath())
		return 0
	}
	fmt.Fprintln(stderr, "usage: clash-speedtest config path")
	return 2
}

func printHelp(w io.Writer) {
	fmt.Fprintln(w, "Usage: clash-speedtest <command> [options]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
	fmt.Fprintln(w, "  current       Measure the currently selected node")
	fmt.Fprintln(w, "  group         Measure nodes in a Clash proxy group")
	fmt.Fprintln(w, "  groups        List selectable Clash proxy groups")
	fmt.Fprintln(w, "  config path   Print the active config path")
	fmt.Fprintln(w, "  config init   Create the default TOML config")
}

func defaultConfigPath() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".config", "clash-speedtest", "config.toml")
	}
	return filepath.Join(".config", "clash-speedtest", "config.toml")
}
```

- [ ] **Step 4: Run the tests and verify they pass**

Run:

```bash
go test ./internal/cli
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add go.mod main.go internal/cli/cli.go internal/cli/cli_test.go
git commit -m "feat: add CLI skeleton"
```

## Task 2: TOML Configuration

**Files:**
- Modify: `go.mod`
- Create: `internal/config/config.go`
- Create: `internal/config/config_test.go`
- Modify: `internal/cli/cli.go`
- Modify: `internal/cli/cli_test.go`

- [ ] **Step 1: Write failing config tests**

Create tests covering default values, TOML round-trip, validation, and `config init` no-overwrite behavior. The core expected API is:

```go
cfg := config.Default()
err := config.WriteDefault(path)
cfg, err := config.Load(path)
err := cfg.Validate()
```

Use a temp directory and assert:

- Default proxy is `http://127.0.0.1:7890`.
- Default controller is `http://127.0.0.1:9090`.
- The OpenAI target accepts `200`, `401`, and `403`.
- `WriteDefault` returns an error if the file already exists.
- Invalid target kind returns an error containing `unsupported target kind`.

- [ ] **Step 2: Run tests and verify they fail**

Run:

```bash
go test ./internal/config ./internal/cli
```

Expected: FAIL because the config package and `config init` command do not exist.

- [ ] **Step 3: Implement config package**

Add dependency:

```bash
go get github.com/BurntSushi/toml@v1.4.0
```

Implement these exported types and functions in `internal/config/config.go`:

```go
type Config struct {
	Clash  ClashConfig  `toml:"clash"`
	Score  ScoreConfig  `toml:"score"`
	Targets []Target    `toml:"targets"`
}

type ClashConfig struct {
	Controller string `toml:"controller"`
	Secret     string `toml:"secret"`
	Proxy      string `toml:"proxy"`
}

type ScoreConfig struct {
	ConnectivityWeight float64 `toml:"connectivity_weight"`
	LatencyWeight      float64 `toml:"latency_weight"`
	ThroughputWeight   float64 `toml:"throughput_weight"`
	StabilityWeight    float64 `toml:"stability_weight"`
}

type Target struct {
	Name         string `toml:"name"`
	Kind         string `toml:"kind"`
	URL          string `toml:"url"`
	Method       string `toml:"method"`
	Timeout      string `toml:"timeout"`
	Weight       float64 `toml:"weight"`
	ExpectStatus []int `toml:"expect_status"`
	Bytes        int64 `toml:"bytes"`
}
```

Also implement:

- `Default() Config`
- `DefaultPath() string`
- `Load(path string) (Config, error)`
- `WriteDefault(path string) error`
- `(Config) Validate() error`
- `(Target) TimeoutDuration() (time.Duration, error)`

- [ ] **Step 4: Wire `config path` and `config init` to config package**

Update `internal/cli/cli.go` so `config path` uses `config.DefaultPath()` and `config init` calls `config.WriteDefault(path)`. Add `--config <path>` support for config subcommands.

- [ ] **Step 5: Run tests and verify they pass**

Run:

```bash
go test ./internal/config ./internal/cli
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add go.mod go.sum internal/config internal/cli
git commit -m "feat: add TOML configuration"
```

## Task 3: Clash Controller Client

**Files:**
- Create: `internal/clash/client.go`
- Create: `internal/clash/client_test.go`

- [ ] **Step 1: Write failing Clash client tests**

Use `httptest.Server` to verify:

- `Groups` filters selector-style groups with more than one option.
- `Select` sends `PUT /proxies/{group}` with `{"name":"node"}`.
- Secret is sent as `Authorization: Bearer secret`.
- A missing group returns an error containing the group name.

- [ ] **Step 2: Run tests and verify they fail**

Run:

```bash
go test ./internal/clash
```

Expected: FAIL because the package does not exist.

- [ ] **Step 3: Implement Clash client**

Implement:

```go
type Client struct {
	BaseURL string
	Secret  string
	HTTP    *http.Client
}

type Group struct {
	Name    string
	Now     string
	Options []string
	Type    string
}

func New(baseURL, secret string, httpClient *http.Client) *Client
func (c *Client) Groups(ctx context.Context) ([]Group, error)
func (c *Client) Group(ctx context.Context, name string) (Group, error)
func (c *Client) Select(ctx context.Context, groupName, nodeName string) error
```

Use Clash API endpoints:

- `GET /proxies`
- `GET /proxies/{name}`
- `PUT /proxies/{name}`

Treat `Selector` and `URLTest` groups with multiple options as listable, but only switch groups that Clash accepts via `PUT`.

- [ ] **Step 4: Run tests and verify they pass**

Run:

```bash
go test ./internal/clash
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/clash
git commit -m "feat: add Clash controller client"
```

## Task 4: Measurement Engine

**Files:**
- Create: `internal/measure/measure.go`
- Create: `internal/measure/measure_test.go`

- [ ] **Step 1: Write failing measurement tests**

Use `httptest.Server` targets to verify:

- HTTP target records expected status as success.
- Unexpected status records failure with an error string.
- Download target counts bytes and calculates Mbps greater than zero.
- Invalid proxy URL returns an error before tests run.

- [ ] **Step 2: Run tests and verify they fail**

Run:

```bash
go test ./internal/measure
```

Expected: FAIL because the package does not exist.

- [ ] **Step 3: Implement measurement package**

Implement:

```go
type Target struct {
	Name         string
	Kind         string
	URL          string
	Method       string
	Timeout      time.Duration
	Weight       float64
	ExpectStatus []int
	Bytes        int64
}

type TargetResult struct {
	Name         string        `json:"name"`
	Kind         string        `json:"kind"`
	Success      bool          `json:"success"`
	StatusCode   int           `json:"status_code,omitempty"`
	Duration     time.Duration `json:"duration"`
	Bytes        int64         `json:"bytes,omitempty"`
	BytesPerSec  float64       `json:"bytes_per_sec,omitempty"`
	Error        string        `json:"error,omitempty"`
}

type Runner struct {
	ProxyURL string
}

func (r Runner) Run(ctx context.Context, targets []Target) ([]TargetResult, error)
```

Use `http.Transport{Proxy: http.ProxyURL(proxyURL)}` and per-target context timeouts. For HTTP targets, read and discard a small bounded body. For download targets, copy the response body to `io.Discard` and measure bytes and duration.

- [ ] **Step 4: Run tests and verify they pass**

Run:

```bash
go test ./internal/measure
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/measure
git commit -m "feat: add measurement engine"
```

## Task 5: Scoring and Output

**Files:**
- Create: `internal/score/score.go`
- Create: `internal/score/score_test.go`
- Create: `internal/output/output.go`
- Create: `internal/output/output_test.go`

- [ ] **Step 1: Write failing score tests**

Verify:

- A node with all important targets successful scores higher than one with OpenAI failure.
- Higher latency lowers score.
- Higher download throughput raises score within a bounded contribution.
- Results sort by score descending.

- [ ] **Step 2: Write failing output tests**

Verify:

- Table output includes rank, node name, score, exit IP, OpenAI, GitHub, npm, Mbps, and failures.
- JSON output is valid JSON and includes target details.

- [ ] **Step 3: Run tests and verify they fail**

Run:

```bash
go test ./internal/score ./internal/output
```

Expected: FAIL because the packages do not exist.

- [ ] **Step 4: Implement score package**

Implement:

```go
type NodeResult struct {
	NodeName string
	ExitIP   string
	Region   string
	Targets  []measure.TargetResult
	Score    float64
	Failures []string
}

type Weights struct {
	Connectivity float64
	Latency      float64
	Throughput   float64
	Stability    float64
}

func Calculate(result NodeResult, weights Weights) NodeResult
func Sort(results []NodeResult)
```

Normalize score to `0..100`. Use target success ratio, average successful duration, aggregate throughput, and failure count.

- [ ] **Step 5: Implement output package**

Implement:

```go
func WriteTable(w io.Writer, results []score.NodeResult) error
func WriteJSON(w io.Writer, results []score.NodeResult) error
```

Use `text/tabwriter` for stable table formatting and `encoding/json` with indentation for JSON.

- [ ] **Step 6: Run tests and verify they pass**

Run:

```bash
go test ./internal/score ./internal/output
```

Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add internal/score internal/output
git commit -m "feat: add scoring and output"
```

## Task 6: Application Workflows

**Files:**
- Create: `internal/app/app.go`
- Create: `internal/app/app_test.go`
- Modify: `internal/cli/cli.go`
- Modify: `internal/cli/cli_test.go`

- [ ] **Step 1: Write failing app workflow tests**

Use fake Clash and fake measurer interfaces to verify:

- `Current` runs measurement once and returns one scored result.
- `Groups` lists selector groups.
- `Group` stores the original node, tests all options, and restores the original node.
- Per-node measurement failure records failure and continues.
- Restore failure is returned as a warning string.

- [ ] **Step 2: Run tests and verify they fail**

Run:

```bash
go test ./internal/app ./internal/cli
```

Expected: FAIL because app workflows and command dispatch are incomplete.

- [ ] **Step 3: Implement app workflows**

Define interfaces in `internal/app/app.go`:

```go
type Clash interface {
	Groups(ctx context.Context) ([]clash.Group, error)
	Group(ctx context.Context, name string) (clash.Group, error)
	Select(ctx context.Context, groupName, nodeName string) error
}

type Measurer interface {
	Run(ctx context.Context, targets []measure.Target) ([]measure.TargetResult, error)
}
```

Implement:

```go
func Current(ctx context.Context, cfg config.Config, measurer Measurer) ([]score.NodeResult, error)
func Groups(ctx context.Context, client Clash) ([]clash.Group, error)
func Group(ctx context.Context, cfg config.Config, client Clash, measurerFactory func(node string) Measurer, groupName string, cooldown time.Duration) ([]score.NodeResult, []string, error)
```

Map `config.Target` to `measure.Target` in this layer.

- [ ] **Step 4: Wire CLI commands**

Update `internal/cli/cli.go` to support:

```bash
clash-speedtest current
clash-speedtest groups
clash-speedtest group [name]
clash-speedtest targets list
clash-speedtest config init
```

Implement shared flags:

```text
--config
--controller
--secret
--proxy
--timeout
--json
--non-interactive
```

For `group` without a name, call interactive group selection only when stdin is a terminal. If not interactive, return an error that includes `run clash-speedtest groups`.

- [ ] **Step 5: Run tests and verify they pass**

Run:

```bash
go test ./internal/app ./internal/cli
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/app internal/cli
git commit -m "feat: wire CLI workflows"
```

## Task 7: End-to-End Verification and README

**Files:**
- Create: `README.md`
- Modify: `docs/superpowers/specs/2026-04-24-clash-speedtest-design.md` only if implementation decisions need clarification.

- [ ] **Step 1: Add README**

Create `README.md` with:

- Purpose.
- Install/build command.
- Clash Verge External Controller requirement for group mode.
- TOML config example.
- Example commands.
- Note that `current` does not require Controller.

- [ ] **Step 2: Run full automated verification**

Run:

```bash
go test ./...
go build ./...
```

Expected: both commands exit 0.

- [ ] **Step 3: Run smoke commands**

Run:

```bash
go run . --help
go run . config path
go run . targets list
```

Expected:

- Help prints the command list.
- Config path prints the default TOML path.
- Targets list prints the built-in target names.

- [ ] **Step 4: Commit**

```bash
git add README.md docs/superpowers/plans/2026-04-24-clash-speedtest-implementation.md
git commit -m "docs: add implementation plan and usage"
```

## Self-Review

- Spec coverage: The plan covers TOML config, current mode, groups listing, group traversal, interactive selection behavior, Clash restoration, scoring, table output, JSON output, tests, and README.
- Scope: This is one coherent CLI implementation. It does not include GUI or subscription rewriting, matching the non-goals.
- Type consistency: Config target, measurement target, score result, and output result boundaries are explicit. The app layer owns mapping between config and measurement types.
- Verification: Every task has a failing-test step, passing-test step, and commit step. Final verification runs `go test ./...` and `go build ./...`.
