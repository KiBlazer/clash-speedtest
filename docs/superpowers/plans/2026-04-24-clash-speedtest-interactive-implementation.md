# clash-speedtest Interactive Mode Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a beginner-friendly default interactive mode so running `clash-speedtest` with no arguments auto-detects Clash Verge, lets the user pick a group, tests nodes, recommends the best node, and optionally switches to it.

**Architecture:** Keep existing non-interactive commands intact. Add a small `internal/detect` package for Controller/proxy detection and extend `internal/cli` with prompt helpers and `runInteractive` orchestration.

**Tech Stack:** Go 1.22, standard library, existing internal packages, existing `golang.org/x/term` TTY detection.

---

## File Structure

- Create `internal/detect/detect.go`: controller and proxy candidate probing.
- Create `internal/detect/detect_test.go`: fake Controller and proxy detection tests.
- Modify `internal/cli/cli.go`: route no-args to interactive mode, add confirm prompt and recommendation switch.
- Modify `internal/cli/cli_test.go`: prompt and no-arg behavior tests.
- Modify `README.md`: document no-arg interactive usage.

## Tasks

### Task 1: Detection Package

- [ ] Write failing tests for Controller candidate selection and proxy candidate selection.
- [ ] Implement `detect.Controller` and `detect.Proxy`.
- [ ] Run `go test ./internal/detect` and verify pass.

### Task 2: Prompt Helpers

- [ ] Write failing tests for group selection and yes/no confirmation.
- [ ] Implement `confirm` with default yes.
- [ ] Keep existing `selectGroup` behavior.
- [ ] Run `go test ./internal/cli` and verify pass.

### Task 3: Interactive Workflow

- [ ] Write failing CLI test showing no-arg mode detects candidates, selects a group from stdin, cancels safely, and exits 0.
- [ ] Implement `runInteractive`.
- [ ] Add post-test recommendation prompt and call `Select` when confirmed.
- [ ] Run `go test ./internal/cli ./internal/detect` and verify pass.

### Task 4: Docs and Verification

- [ ] Update README with `clash-speedtest` no-arg usage.
- [ ] Run `go test ./...`.
- [ ] Run `go build ./...`.
- [ ] Manually validate `go run .` on this machine.
- [ ] Commit the implementation.

## Self-Review

- Spec coverage: Covers no-arg startup, auto-detection, group menu, pre-test warning, sorted output, recommendation switch, and existing command compatibility.
- Scope: Simple menu only, no full-screen TUI.
- Type consistency: Detection returns strings used to override `config.Config`; CLI continues using existing `app.Group`, `output.WriteTable`, and `clash.Client`.
