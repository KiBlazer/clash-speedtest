package score

import (
	"sort"
	"strings"
	"time"

	"clash-speedtest/internal/measure"
)

type NodeResult struct {
	NodeName string                 `json:"node_name"`
	ExitIP   string                 `json:"exit_ip,omitempty"`
	Region   string                 `json:"region,omitempty"`
	Targets  []measure.TargetResult `json:"targets"`
	Score    float64                `json:"score"`
	Failures []string               `json:"failures,omitempty"`
}

type Weights struct {
	Connectivity float64
	Latency      float64
	Throughput   float64
	Stability    float64
}

func Calculate(result NodeResult, weights Weights) NodeResult {
	if len(result.Targets) == 0 {
		result.Score = 0
		result.Failures = append(result.Failures, "no targets")
		return result
	}

	var totalTargetWeight float64
	var okWeight float64
	var latencySum time.Duration
	var latencyWeight float64
	var bytesPerSec float64
	var throughputWeight float64
	var failedWeight float64
	failures := append([]string{}, result.Failures...)

	for _, target := range result.Targets {
		targetWeight := target.Weight
		if targetWeight <= 0 {
			targetWeight = 1
		}
		totalTargetWeight += targetWeight
		if target.Success {
			okWeight += targetWeight
			if target.Duration > 0 {
				latencySum += time.Duration(float64(target.Duration) * targetWeight)
				latencyWeight += targetWeight
			}
			if target.BytesPerSec > bytesPerSec {
				bytesPerSec = target.BytesPerSec
			}
			if target.Kind == "download" && target.BytesPerSec > 0 {
				throughputWeight += targetWeight
			}
			continue
		}
		if target.Error != "" {
			failures = append(failures, target.Name+": "+target.Error)
		} else {
			failures = append(failures, target.Name+": failed")
		}
		failedWeight += targetWeight
	}

	if totalTargetWeight == 0 {
		totalTargetWeight = float64(len(result.Targets))
	}
	connectivity := okWeight / totalTargetWeight
	latency := 0.0
	if latencyWeight > 0 {
		avg := latencySum.Seconds() / latencyWeight
		latency = clamp01(1 - avg/5)
	}
	throughput := clamp01(bytesPerSec/(25*1024*1024)) * clamp01(throughputWeight/totalTargetWeight)
	stability := clamp01(1 - failedWeight/totalTargetWeight)

	totalWeight := weights.Connectivity + weights.Latency + weights.Throughput + weights.Stability
	if totalWeight <= 0 {
		weights = Weights{Connectivity: 0.45, Latency: 0.30, Throughput: 0.20, Stability: 0.05}
		totalWeight = 1
	}
	score := (connectivity*weights.Connectivity + latency*weights.Latency + throughput*weights.Throughput + stability*weights.Stability) / totalWeight * 100
	result.Score = clamp(score, 0, 100)
	result.Failures = compactFailures(failures)
	return result
}

func Sort(results []NodeResult) {
	sort.SliceStable(results, func(i, j int) bool {
		return results[i].Score > results[j].Score
	})
}

func compactFailures(items []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(items))
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	return out
}

func clamp01(v float64) float64 { return clamp(v, 0, 1) }

func clamp(v, min, max float64) float64 {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}
