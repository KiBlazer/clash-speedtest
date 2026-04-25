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
