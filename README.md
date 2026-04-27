# clash-speedtest

`clash-speedtest` is a Go CLI for measuring real Clash Verge proxy quality. It is tuned for AI programming workflows, with default targets for OpenAI, GitHub, npm, and reference download throughput.

## Quick Start

Download a binary from GitHub Releases, then verify the checksum from `SHA256SUMS`.

Linux:

```bash
chmod +x ./clash-speedtest-linux-amd64
./clash-speedtest-linux-amd64 current --proxy http://127.0.0.1:7897
```

Windows PowerShell:

```powershell
Expand-Archive .\clash-speedtest-windows-amd64.zip -DestinationPath .\clash-speedtest -Force
cd .\clash-speedtest
.\clash-speedtest-windows-amd64.exe current --proxy http://127.0.0.1:7897
```

`current` only checks the currently selected Clash node. To test every node in a group, Clash Verge must expose its External Controller API.

```bash
clash-speedtest group AnyTLS --controller http://127.0.0.1:9090 --proxy http://127.0.0.1:7897
```

## Build

```bash
go build ./...
go build -o clash-speedtest .
```

Release binaries:

```bash
make release
```

This creates:

```text
bin/clash-speedtest-linux-amd64
bin/clash-speedtest-linux-arm64
bin/clash-speedtest-windows-amd64.exe
```

The default `linux-amd64` release is built as PIE because stripped static `EXEC` binaries can segfault during startup in some Ubuntu WSL2 environments. Use `make linux-amd64-static` only for diagnostics.

GitHub Releases are created from tags:

```bash
git tag v0.1.0
git push origin v0.1.0
```

## Commands

Start the beginner-friendly interactive menu:

```bash
clash-speedtest
```

The interactive menu detects Clash Verge, lets you choose a proxy group, reviews the group's nodes, tests the selected node set, and shows the recommended node. For large groups, use `n` and `p` to move between pages, `/keywords` to filter nodes, `all` to select all nodes, `clear` to clear the filter, Enter to test the current filtered list, and `q` to cancel. Multiple keywords use OR matching, for example `/新加坡 美国 日本`.

Measure the currently selected Clash node:

```bash
clash-speedtest current
```

List selectable proxy groups from Clash External Controller:

```bash
clash-speedtest groups
```

For Clash Verge Rev on Linux, the Controller may be exposed as a Unix socket:

```bash
clash-speedtest groups --controller unix:///tmp/verge/verge-mihomo.sock
```

Test a group by name:

```bash
clash-speedtest group "Proxy"
```

Only test nodes whose names contain a keyword:

```bash
clash-speedtest group AnyTLS --include 新加坡
```

Multiple keywords are supported:

```bash
clash-speedtest group AnyTLS --include 新加坡,美国,日本
```

Choose a group interactively:

```bash
clash-speedtest group
```

Print JSON output:

```bash
clash-speedtest group "Proxy" --json
```

Flags may be placed before or after the group name:

```bash
clash-speedtest group Tuic --controller unix:///tmp/verge/verge-mihomo.sock --proxy http://127.0.0.1:7897
```

List built-in targets:

```bash
clash-speedtest targets list
```

## Configuration

`current` mode only needs the local proxy port. `groups` and `group` mode require Clash Verge's External Controller.

- Proxy port: carries real test traffic, commonly `7897`, `7890`, or `7891`.
- Controller port: manages Clash groups and node selection, commonly `9090` or a custom External Controller port.

Default config path:

```text
~/.config/clash-speedtest/config.toml
```

Create the default config:

```bash
clash-speedtest config init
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
```

Command-line flags override config values:

```bash
clash-speedtest current --proxy http://127.0.0.1:7890
clash-speedtest groups --controller http://127.0.0.1:9090 --secret your-secret
```

Unix socket Controller example:

```toml
[clash]
controller = "unix:///tmp/verge/verge-mihomo.sock"
secret = ""
proxy = "http://127.0.0.1:7897"
```

## Notes

- `current` does not switch nodes and does not require Controller access.
- `group` switches nodes one at a time and attempts to restore the original node afterward.
- The tool is for node quality verification. It does not apply the recommended node after testing.
- A failed target or failed node is recorded in the result instead of aborting the whole group test.
- If the process is killed forcefully, Clash may remain on the last tested node. Normal timeout or Ctrl+C cancellation attempts to restore the original node before exiting.

## Troubleshooting

If interactive startup cannot detect Clash Verge, specify the ports explicitly:

```bash
clash-speedtest current --proxy http://127.0.0.1:7897
clash-speedtest groups --controller http://127.0.0.1:9090
```

On Windows, PowerShell requires `.\` for executables in the current directory:

```powershell
.\clash-speedtest-windows-amd64.exe --help
```

If `groups` fails but `current` works, the proxy port is available but the Controller API is not. Enable External Controller in Clash Verge, then retry:

```powershell
curl.exe -v http://127.0.0.1:9090/proxies
```

If WSL2 cannot reach a Windows-side proxy on `127.0.0.1`, try the Windows host address:

```bash
WIN_HOST=$(ip route | awk '/default/ {print $3}')
clash-speedtest current --proxy http://$WIN_HOST:7897
```
