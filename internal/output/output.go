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
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "RANK\tNODE\tSCORE\tEXIT\tOPENAI\tGITHUB\tNPM\tMBPS\tFAILURES")
	for i, result := range results {
		fmt.Fprintf(tw, "%d\t%s\t%.1f\t%s\t%s\t%s\t%s\t%.1f\t%s\n",
			i+1,
			result.NodeName,
			result.Score,
			exit(result),
			targetStatus(result, "openai"),
			targetStatus(result, "github"),
			targetStatus(result, "npm"),
			mbps(result),
			strings.Join(result.Failures, "; "),
		)
	}
	return tw.Flush()
}

func WriteJSON(w io.Writer, results []score.NodeResult) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(results)
}

func exit(result score.NodeResult) string {
	if result.Region != "" {
		return strings.TrimSpace(result.ExitIP + " " + result.Region)
	}
	return result.ExitIP
}

func targetStatus(result score.NodeResult, key string) string {
	for _, target := range result.Targets {
		if strings.Contains(strings.ToLower(target.Name), key) {
			if target.Success {
				return duration(target.Duration)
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
