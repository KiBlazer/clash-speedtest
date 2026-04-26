package output

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"clash-speedtest/internal/measure"
	"clash-speedtest/internal/score"
)

func TestWriteTable(t *testing.T) {
	results := []score.NodeResult{
		{
			NodeName: "node-a",
			ExitIP:   "1.2.3.4",
			Region:   "US",
			Score:    88.8,
			Targets: []measure.TargetResult{
				{Name: "openai", Success: true, Duration: 100 * time.Millisecond},
				{Name: "github-api", Success: true, Duration: 200 * time.Millisecond},
				{Name: "npm", Success: false, Error: `Get "https://registry.npmjs.org/": context deadline exceeded`},
				{Name: "cloudflare-download", Success: false, Error: `Get "https://speed.cloudflare.com/__down?bytes=25000000": EOF`},
			},
			Failures: []string{
				`npm: Get "https://registry.npmjs.org/": context deadline exceeded`,
				`cloudflare-download: Get "https://speed.cloudflare.com/__down?bytes=25000000": EOF`,
			},
		},
	}
	var buf bytes.Buffer
	if err := WriteTable(&buf, results); err != nil {
		t.Fatalf("WriteTable: %v", err)
	}
	out := buf.String()
	for _, want := range []string{
		"Recommended node: node-a",
		"Reason: AI ok 100ms",
		"RANK", "NODE", "SCORE", "AI", "DEV", "SPEED", "STABILITY", "FLAGS",
		"node-a", "88.8", "ok 100ms", "partial", "poor", "npm-timeout", "dl-eof",
		"Failure details:",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("table = %q, missing %q", out, want)
		}
	}
	for _, notWant := range []string{"FAILURES", "https://registry.npmjs.org", "https://speed.cloudflare.com", "context deadline exceeded"} {
		if strings.Contains(out, notWant) {
			t.Fatalf("table = %q, should not contain %q", out, notWant)
		}
	}
}

func TestWriteTableAlignsWideNodeNames(t *testing.T) {
	results := []score.NodeResult{
		{
			NodeName: "🇺🇸12美国旧金山-全网优化(AnyTLS)",
			Score:    78.7,
			Targets: []measure.TargetResult{
				{Name: "openai", Success: true, Duration: 329 * time.Millisecond},
				{Name: "github-api", Success: true, Duration: 200 * time.Millisecond},
				{Name: "npm", Success: true, Duration: 300 * time.Millisecond},
				{Name: "cloudflare-download", Success: true, BytesPerSec: 15_762_500},
			},
		},
		{
			NodeName: "44美国维加斯-全网优化(AnyTLS)",
			Score:    78.1,
			Targets: []measure.TargetResult{
				{Name: "openai", Success: true, Duration: 489 * time.Millisecond},
				{Name: "github-api", Success: true, Duration: 200 * time.Millisecond},
				{Name: "npm", Success: true, Duration: 300 * time.Millisecond},
				{Name: "cloudflare-download", Success: true, BytesPerSec: 14_325_000},
			},
		},
	}
	var buf bytes.Buffer
	if err := WriteTable(&buf, results); err != nil {
		t.Fatalf("WriteTable: %v", err)
	}
	tableLines := linesWithPrefix(buf.String(), "RANK", "1", "2")
	if len(tableLines) != 3 {
		t.Fatalf("table lines = %#v", tableLines)
	}
	scoreColumn := displayIndex(tableLines[0], "SCORE")
	aiColumn := displayIndex(tableLines[0], "AI")
	for _, line := range tableLines[1:] {
		if got := displayIndex(line, "78."); got != scoreColumn {
			t.Fatalf("score column = %d, want %d in %q", got, scoreColumn, line)
		}
		if got := displayIndex(line, "ok "); got != aiColumn {
			t.Fatalf("ai column = %d, want %d in %q", got, aiColumn, line)
		}
	}
}

func TestWriteJSON(t *testing.T) {
	results := []score.NodeResult{{NodeName: "node-a", Targets: []measure.TargetResult{{Name: "openai", Success: true}}}}
	var buf bytes.Buffer
	if err := WriteJSON(&buf, results); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	var decoded []score.NodeResult
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
		t.Fatalf("json: %v", err)
	}
	if decoded[0].Targets[0].Name != "openai" {
		t.Fatalf("decoded = %#v", decoded)
	}
}

func linesWithPrefix(text string, prefixes ...string) []string {
	lines := []string{}
	for _, line := range strings.Split(text, "\n") {
		for _, prefix := range prefixes {
			if strings.HasPrefix(line, prefix) {
				lines = append(lines, line)
				break
			}
		}
	}
	return lines
}
