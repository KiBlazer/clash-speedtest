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
	results := []score.NodeResult{{
		NodeName: "node-a",
		ExitIP:   "1.2.3.4",
		Region:   "US",
		Score:    88.8,
		Targets: []measure.TargetResult{
			{Name: "openai", Success: true, Duration: 100 * time.Millisecond},
			{Name: "github-api", Success: true, Duration: 200 * time.Millisecond},
			{Name: "npm", Success: false, Error: "timeout"},
			{Name: "cloudflare-download", Success: true, BytesPerSec: 12_500_000},
		},
		Failures: []string{"npm: timeout"},
	}}
	var buf bytes.Buffer
	if err := WriteTable(&buf, results); err != nil {
		t.Fatalf("WriteTable: %v", err)
	}
	out := buf.String()
	for _, want := range []string{"RANK", "node-a", "88.8", "1.2.3.4 US", "100.0", "npm: timeout"} {
		if !strings.Contains(out, want) {
			t.Fatalf("table = %q, missing %q", out, want)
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
