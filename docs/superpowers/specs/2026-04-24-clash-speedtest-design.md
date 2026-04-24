# clash-speedtest Design

## Purpose

`clash-speedtest` is a Go CLI for measuring real proxy quality through Clash Verge. It is optimized for AI programming work rather than general entertainment or streaming. The tool measures the currently selected node and can also use Clash's External Controller API to enumerate a selected proxy group, test every node, rank the results, and restore the original node afterward.

The first version is a standalone command-line project under:

```text
/home/ming/space/kiblazer/clash-speedtest
```

The command name is:

```text
clash-speedtest
```

## Goals

- Measure real proxy behavior through the local Clash Verge proxy port.
- Optimize scoring for AI programming workflows, including OpenAI access, GitHub, npm, and general download throughput.
- Support both manual current-node testing and automated group traversal.
- Discover available Clash proxy groups when the user does not know the group name.
- Use TOML configuration to avoid YAML indentation issues.
- Provide terminal table output for humans and JSON output for scripts.

## Non-Goals

- Replace Clash Verge's subscription management.
- Modify subscription files or rewrite Clash configuration.
- Build a GUI or Web UI in the first version.
- Benchmark every possible application protocol.
- Guarantee that results represent all future network conditions; tests are point-in-time measurements.

## Commands

### Current Node

```bash
clash-speedtest current
```

Measures the node currently selected in Clash Verge. This command does not require the Clash External Controller. It only needs the local proxy address, for example `http://127.0.0.1:7890`.

### Group Test

```bash
clash-speedtest group
clash-speedtest group "Proxy Group Name"
```

When a group name is provided, the tool tests all nodes in that group.

When no group name is provided, the tool connects to Clash External Controller, detects selector-style proxy groups with multiple options, displays them in an interactive terminal prompt, and lets the user pick one by number.

Example:

```text
Available proxy groups:

  1. Proxy                 42 nodes, current: AUTO
  2. AI                    18 nodes, current: DIRECT
  3. Global Media          36 nodes, current: Hong Kong 01

Select group [1-3]:
```

If the process is running without a TTY and no group name is provided, the command exits with a clear message telling the user to run `clash-speedtest groups` first or pass the group name explicitly.

### Groups

```bash
clash-speedtest groups
```

Lists selectable Clash proxy groups, their current selected node, and node count.

### Config

```bash
clash-speedtest config init
clash-speedtest config path
```

`config init` writes a default TOML configuration if one does not already exist.

`config path` prints the active configuration path.

## Important Flags

```bash
--config ~/.config/clash-speedtest/config.toml
--controller http://127.0.0.1:9090
--secret xxx
--proxy http://127.0.0.1:7890
--timeout 10s
--json
--non-interactive
```

Command-line flags override TOML configuration values.

## Configuration

The default config path is:

```text
~/.config/clash-speedtest/config.toml
```

Example:

```toml
[clash]
controller = "http://127.0.0.1:9090"
secret = ""
proxy = "http://127.0.0.1:7890"

[score]
connectivity_weight = 0.45
latency_weight = 0.30
throughput_weight = 0.20
stability_weight = 0.05

[[targets]]
name = "openai"
kind = "http"
url = "https://api.openai.com/v1/models"
method = "GET"
timeout = "8s"
weight = 3.0
expect_status = [200, 401, 403]

[[targets]]
name = "github-api"
kind = "http"
url = "https://api.github.com/rate_limit"
method = "GET"
timeout = "8s"
weight = 2.0
expect_status = [200]

[[targets]]
name = "npm"
kind = "http"
url = "https://registry.npmjs.org/"
method = "GET"
timeout = "8s"
weight = 1.5
expect_status = [200]

[[targets]]
name = "cloudflare-download"
kind = "download"
url = "https://speed.cloudflare.com/__down?bytes=25000000"
timeout = "20s"
weight = 1.0
bytes = 25000000
```

The default configuration is built into the binary so the tool can run before a config file exists. `config init` materializes the defaults for editing.

## Architecture

### CLI Layer

The CLI layer parses commands, flags, configuration path, output format, and interactive behavior. It delegates all Clash operations and tests to internal packages.

Planned commands:

- `current`
- `group [name]`
- `groups`
- `config init`
- `config path`
- `targets list`

### Config Layer

The config layer loads TOML, applies defaults, validates targets, and merges CLI overrides. Invalid durations, unsupported target kinds, or missing URLs produce clear errors before testing starts.

### Clash Controller Client

The Clash client wraps the External Controller API:

- Fetch proxy and proxy group data.
- Identify selector-style groups with multiple available nodes.
- Read the current selected node for a group.
- Switch a group to a selected node.
- Restore the original selected node after a group test.

The client supports an optional `Authorization: Bearer <secret>` header.

### Test Engine

The test engine receives a proxy URL and a list of targets. It creates HTTP clients that force traffic through the configured proxy and measures:

- Reachability.
- HTTP status.
- DNS and connect timing where available.
- Time to first byte where available.
- Total request duration.
- Download bytes and bytes per second for download targets.
- Error messages for failed targets.

For each node, lightweight HTTP targets may run concurrently. Download targets run with stricter limits to avoid distorting results.

### Scorer

The scorer converts raw target results into a single score and supporting breakdown:

- Connectivity has the highest weight.
- AI programming targets such as OpenAI, GitHub, and npm are more important than generic throughput.
- Latency contributes meaningfully but does not dominate the score.
- Throughput is useful as a secondary signal.
- Timeouts and failed required targets receive strong penalties.

The output should make both the final score and the reason for the ranking visible.

### Output Layer

Default output is a terminal table sorted by score descending. JSON output includes enough detail for scripts or future Web UI work.

Table output should include:

- Rank.
- Node name.
- Score.
- Exit IP and country or region when available.
- OpenAI result.
- GitHub result.
- npm result.
- Download Mbps.
- Failure summary.

## Data Flow

### `current`

1. Load default config, TOML config, and CLI overrides.
2. Build a proxied HTTP client.
3. Query exit IP through the proxy.
4. Run configured test targets.
5. Score the result.
6. Print table or JSON output.

### `group`

1. Load config and CLI overrides.
2. Connect to Clash External Controller.
3. Resolve the target group from the argument or interactive selection.
4. Read and store the current selected node.
5. Iterate through the group's nodes.
6. Switch the group to the candidate node.
7. Wait a short cooldown, defaulting to about 800 ms.
8. Query exit IP and run test targets through the configured proxy.
9. Score and record the node result.
10. Continue after per-node failures.
11. Restore the original selected node.
12. Print sorted results and recommended node.

## Error Handling

- `current` works without the Clash Controller and only fails if the proxy or targets cannot be used.
- `group` fails early if the controller cannot be reached or the group does not exist.
- If no group name is supplied and no TTY is available, the tool instructs the user to run `groups` or pass a group name.
- A failed target marks only that target as failed.
- A failed node test does not stop the whole group test.
- The tool attempts to restore the original node at the end of group testing.
- If restoration fails, the output clearly states that Clash may still be on the last tested node.

## Testing Strategy

Unit tests:

- TOML config parsing and validation.
- CLI flag override behavior.
- Clash API response parsing.
- Scoring calculations.
- JSON output shape.

Integration-style tests with local HTTP test servers:

- HTTP target success and failure.
- Download target byte counting.
- Proxy client wiring where practical.
- Mock Clash Controller group listing, switching, and restoration.

Manual validation:

```bash
clash-speedtest config init
clash-speedtest config path
clash-speedtest current
clash-speedtest groups
clash-speedtest group
clash-speedtest group "Some Group" --json
```

## Acceptance Criteria

- The project builds as a Go CLI.
- `config init` creates a valid TOML config.
- `current` measures the currently selected Clash node through the configured proxy.
- `groups` lists selectable Clash proxy groups.
- `group` without a name offers an interactive group picker when a TTY is available.
- `group <name>` tests every node in that group.
- Automated group testing restores the original selected node when possible.
- A failed target or node does not abort the whole group test.
- Table and JSON output both work.
- Default targets and scoring are oriented toward AI programming workflows.
