package output

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"clash-speedtest/internal/score"
)

func WriteTable(w io.Writer, results []score.NodeResult) error {
	if len(results) > 0 {
		best := results[0]
		fmt.Fprintf(w, "\nRecommended node: %s\n", best.NodeName)
		fmt.Fprintf(w, "Reason: AI %s, Dev %s, Speed %.1f Mbps, Stability %s\n\n",
			aiStatus(best),
			devStatus(best),
			mbps(best),
			stability(best),
		)
	}

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "RANK\tNODE\tSCORE\tAI\tDEV\tSPEED\tSTABILITY\tFLAGS")
	for i, result := range results {
		fmt.Fprintf(tw, "%d\t%s\t%.1f\t%s\t%s\t%.1f Mbps\t%s\t%s\n",
			i+1,
			result.NodeName,
			result.Score,
			aiStatus(result),
			devStatus(result),
			mbps(result),
			stability(result),
			flags(result),
		)
	}
	if err := tw.Flush(); err != nil {
		return err
	}

	writeFailureDetails(w, results)
	return nil
}

func WriteJSON(w io.Writer, results []score.NodeResult) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(results)
}

func aiStatus(result score.NodeResult) string {
	return targetSummary(result, "openai")
}

func devStatus(result score.NodeResult) string {
	github := targetSummary(result, "github")
	npm := targetSummary(result, "npm")
	if strings.HasPrefix(github, "ok") && strings.HasPrefix(npm, "ok") {
		return "ok"
	}
	if strings.HasPrefix(github, "ok") || strings.HasPrefix(npm, "ok") {
		return "partial"
	}
	if github == "-" && npm == "-" {
		return "-"
	}
	return "fail"
}

func targetSummary(result score.NodeResult, key string) string {
	for _, target := range result.Targets {
		if strings.Contains(strings.ToLower(target.Name), key) {
			if target.Success {
				return "ok " + duration(target.Duration)
			}
			return "fail"
		}
	}
	return "-"
}

func mbps(result score.NodeResult) float64 {
	var max float64
	for _, target := range result.Targets {
		if target.BytesPerSec > max {
			max = target.BytesPerSec
		}
	}
	return max * 8 / 1000 / 1000
}

func duration(d time.Duration) string {
	if d <= 0 {
		return "ok"
	}
	return d.Round(time.Millisecond).String()
}

func stability(result score.NodeResult) string {
	switch len(result.Failures) {
	case 0:
		return "good"
	case 1:
		return "warn"
	default:
		return "poor"
	}
}

func flags(result score.NodeResult) string {
	labels := shortFailureLabels(result.Failures)
	if len(labels) == 0 {
		return "-"
	}
	return strings.Join(labels, ",")
}

func writeFailureDetails(w io.Writer, results []score.NodeResult) {
	hasFailures := false
	for _, result := range results {
		if len(shortFailureLabels(result.Failures)) > 0 {
			hasFailures = true
			break
		}
	}
	if !hasFailures {
		return
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Failure details:")
	for i, result := range results {
		labels := shortFailureLabels(result.Failures)
		if len(labels) == 0 {
			continue
		}
		fmt.Fprintf(w, "  %d. %s: %s\n", i+1, result.NodeName, strings.Join(labels, ", "))
	}
}

func shortFailureLabels(failures []string) []string {
	seen := map[string]bool{}
	labels := []string{}
	for _, failure := range failures {
		label := shortFailureLabel(failure)
		if label == "" || seen[label] {
			continue
		}
		seen[label] = true
		labels = append(labels, label)
	}
	return labels
}

func shortFailureLabel(failure string) string {
	lower := strings.ToLower(failure)
	target := "target"
	switch {
	case strings.Contains(lower, "openai"):
		target = "openai"
	case strings.Contains(lower, "github"):
		target = "github"
	case strings.Contains(lower, "npm"):
		target = "npm"
	case strings.Contains(lower, "cloudflare") || strings.Contains(lower, "download"):
		target = "dl"
	}

	reason := "fail"
	switch {
	case strings.Contains(lower, "deadline") || strings.Contains(lower, "timeout"):
		reason = "timeout"
	case strings.Contains(lower, "eof"):
		reason = "eof"
	case strings.Contains(lower, "no targets"):
		reason = "no-targets"
	}
	return target + "-" + reason
}
