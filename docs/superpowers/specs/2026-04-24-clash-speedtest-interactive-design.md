# clash-speedtest Interactive Mode Design

## Purpose

Add a beginner-friendly default mode to `clash-speedtest`. Running the command without arguments should guide the user through detection, group selection, node testing, result review, and optional switching to the recommended node.

This is not a full-screen TUI yet. It is a simple interactive terminal menu that can later evolve into a richer TUI.

## Goals

- Make `clash-speedtest` useful for non-technical users with no flags.
- Auto-detect the local Clash Verge proxy and Controller when possible.
- Let the user choose a proxy group from a numbered menu.
- Explain before testing that the selected group will be temporarily switched and restored.
- Show sorted results with the best AI-programming node first.
- Offer to switch the group to the recommended node after testing.
- Keep existing power-user commands unchanged.

## Non-Goals

- Build a full-screen `htop`-style TUI in this iteration.
- Replace the existing CLI commands.
- Persist a chosen node automatically without asking.
- Edit Clash subscription files.

## Default Command

Running:

```bash
clash-speedtest
```

starts interactive mode.

Existing commands remain available:

```bash
clash-speedtest current
clash-speedtest groups
clash-speedtest group Tuic
clash-speedtest targets list
clash-speedtest config init
```

## Detection

Interactive mode first loads TOML config if it exists. Then it fills missing values through auto-detection.

Controller detection order:

1. Config value, if present.
2. Unix socket: `unix:///tmp/verge/verge-mihomo.sock`.
3. HTTP Controller: `http://127.0.0.1:9090`.

Proxy detection order:

1. Config value, if present.
2. `http://127.0.0.1:7897`.
3. `http://127.0.0.1:7890`.
4. `http://127.0.0.1:7891`.

Detection should verify each candidate, not merely check that a port exists:

- Controller candidate is valid if `GET /proxies` succeeds.
- Proxy candidate is valid if at least one lightweight HTTPS target can be reached through it.

If detection fails, the tool prints a clear message explaining how to use explicit flags:

```bash
clash-speedtest group Tuic --controller unix:///tmp/verge/verge-mihomo.sock --proxy http://127.0.0.1:7897
```

## Interaction Flow

Example:

```text
Detecting Clash Verge...
  ok  Controller: unix:///tmp/verge/verge-mihomo.sock
  ok  Proxy:      http://127.0.0.1:7897

Select a group to test:

  1. ChatGPT        38 nodes  current: auto
  2. Tuic            3 nodes  current: Canada
  3. AnyTLS         39 nodes  current: auto

Enter group number:
```

After selection:

```text
About to test Tuic, 3 nodes.
The tool will temporarily switch this Clash group and restore the original node afterward.

Continue? [Y/n]
```

After testing:

```text
Recommended node: Canada

RANK  NODE  SCORE  OPENAI  GITHUB  NPM  MBPS  FAILURES
...

Switch Tuic to Canada? [Y/n]
```

If the user confirms, the tool switches the group to the recommended node. If switching fails, it reports the error.

## Sorting and Recommendation

The recommendation is the first row after scoring and sorting. Scoring remains oriented toward AI programming:

- OpenAI, GitHub, and npm are more important than download throughput.
- Generic download throughput is a secondary signal.
- Failed important targets should push a node down even when download speed is good.

## Error Handling

- If Controller detection fails, show manual command examples.
- If proxy detection fails, show likely proxy ports and suggest checking Clash Verge settings.
- If no selectable groups exist, explain that no selector-style groups were found.
- If the user cancels before testing, exit with code 0.
- If testing completes but restore fails, warn that Clash may remain on the last tested node.
- If switching to the recommended node fails, show the node name and Controller error.

## Testing Strategy

Unit tests:

- Controller candidate detection chooses Unix socket before HTTP when both work.
- Proxy candidate detection chooses the first working proxy.
- Interactive group selection accepts valid numbers and rejects invalid input.
- Confirmation prompt defaults to yes.
- Cancel before testing exits without running node tests.
- Confirming recommendation calls `Select` with the recommended node.

Manual validation:

```bash
go run .
go run . groups --controller unix:///tmp/verge/verge-mihomo.sock
go run . group Tuic --controller unix:///tmp/verge/verge-mihomo.sock --proxy http://127.0.0.1:7897
```

## Acceptance Criteria

- `clash-speedtest` with no arguments starts interactive mode.
- The tool auto-detects this machine's Clash Verge Unix Controller.
- The tool auto-detects this machine's proxy port `7897`.
- The user can select a group by number.
- The user is warned before temporary node switching.
- Results are sorted by AI-programming score.
- The user can choose whether to switch to the recommended node.
- Existing non-interactive commands continue to work.
