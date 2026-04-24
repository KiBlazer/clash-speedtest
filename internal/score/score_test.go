package score

import (
	"testing"
	"time"

	"clash-speedtest/internal/measure"
)

func TestCalculatePenalizesImportantFailure(t *testing.T) {
	weights := Weights{Connectivity: 0.45, Latency: 0.30, Throughput: 0.20, Stability: 0.05}
	good := Calculate(NodeResult{NodeName: "good", Targets: []measure.TargetResult{
		{Name: "openai", Success: true, Duration: 200 * time.Millisecond},
		{Name: "github-api", Success: true, Duration: 300 * time.Millisecond},
		{Name: "cloudflare-download", Success: true, Duration: time.Second, BytesPerSec: 20 * 1024 * 1024},
	}}, weights)
	bad := Calculate(NodeResult{NodeName: "bad", Targets: []measure.TargetResult{
		{Name: "openai", Success: false, Error: "timeout"},
		{Name: "github-api", Success: true, Duration: 300 * time.Millisecond},
		{Name: "cloudflare-download", Success: true, Duration: time.Second, BytesPerSec: 20 * 1024 * 1024},
	}}, weights)
	if good.Score <= bad.Score {
		t.Fatalf("good score %.2f <= bad score %.2f", good.Score, bad.Score)
	}
	if len(bad.Failures) == 0 {
		t.Fatalf("expected failure summary")
	}
}

func TestLatencyAndThroughputAffectScore(t *testing.T) {
	weights := Weights{Connectivity: 0.45, Latency: 0.30, Throughput: 0.20, Stability: 0.05}
	fast := Calculate(NodeResult{Targets: []measure.TargetResult{{Name: "openai", Success: true, Duration: 100 * time.Millisecond, BytesPerSec: 25 * 1024 * 1024}}}, weights)
	slow := Calculate(NodeResult{Targets: []measure.TargetResult{{Name: "openai", Success: true, Duration: 4 * time.Second, BytesPerSec: 1024}}}, weights)
	if fast.Score <= slow.Score {
		t.Fatalf("fast %.2f <= slow %.2f", fast.Score, slow.Score)
	}
}

func TestSortDescending(t *testing.T) {
	results := []NodeResult{{NodeName: "b", Score: 20}, {NodeName: "a", Score: 90}}
	Sort(results)
	if results[0].NodeName != "a" {
		t.Fatalf("results = %#v", results)
	}
}
