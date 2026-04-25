# Node Filter Pagination Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add paginated node review and keyword filtering before group tests.

**Architecture:** Add node filtering in `internal/app` so CLI and interactive modes share the same filtered execution path. Add pagination and filter prompts in `internal/cli` only.

**Tech Stack:** Go 1.22 standard library.

---

## Tasks

- [ ] Add tests for filtering group options by keyword.
- [ ] Implement filtered group execution in `internal/app`.
- [ ] Add CLI `--include` flag and tests.
- [ ] Add interactive paginated node selection helper and tests.
- [ ] Wire helper into `runInteractive`.
- [ ] Update README.
- [ ] Run `go test ./...`, `go build ./...`, rebuild binary, and commit.
