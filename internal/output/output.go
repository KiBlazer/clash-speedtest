package output

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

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

	rows := [][]string{{"RANK", "NODE", "SCORE", "AI", "DEV", "SPEED", "STABILITY", "FLAGS"}}
	for i, result := range results {
		rows = append(rows, []string{
			fmt.Sprintf("%d", i+1),
			result.NodeName,
			fmt.Sprintf("%.1f", result.Score),
			aiStatus(result),
			devStatus(result),
			fmt.Sprintf("%.1f Mbps", mbps(result)),
			stability(result),
			flags(result),
		})
	}
	writeAlignedRows(w, rows)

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

func writeAlignedRows(w io.Writer, rows [][]string) {
	if len(rows) == 0 {
		return
	}
	widths := make([]int, len(rows[0]))
	for _, row := range rows {
		for i, cell := range row {
			if width := displayWidth(cell); width > widths[i] {
				widths[i] = width
			}
		}
	}
	for _, row := range rows {
		for i, cell := range row {
			if i > 0 {
				fmt.Fprint(w, "  ")
			}
			fmt.Fprint(w, cell)
			if i < len(row)-1 {
				fmt.Fprint(w, strings.Repeat(" ", widths[i]-displayWidth(cell)))
			}
		}
		fmt.Fprintln(w)
	}
}

func displayIndex(text string, needle string) int {
	index := strings.Index(text, needle)
	if index < 0 {
		return -1
	}
	return displayWidth(text[:index])
}

func displayWidth(text string) int {
	width := 0
	for len(text) > 0 {
		r, size := utf8.DecodeRuneInString(text)
		text = text[size:]
		width += runeWidth(r)
	}
	return width
}

func runeWidth(r rune) int {
	if r == utf8.RuneError {
		return 1
	}
	if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || r == '\ufe0f' {
		return 0
	}
	if isWideRune(r) {
		return 2
	}
	return 1
}

func isWideRune(r rune) bool {
	switch {
	case r >= 0x1100 && r <= 0x115f,
		r >= 0x2329 && r <= 0x232a,
		r >= 0x2e80 && r <= 0xa4cf,
		r >= 0xac00 && r <= 0xd7a3,
		r >= 0xf900 && r <= 0xfaff,
		r >= 0xfe10 && r <= 0xfe19,
		r >= 0xfe30 && r <= 0xfe6f,
		r >= 0xff00 && r <= 0xff60,
		r >= 0xffe0 && r <= 0xffe6,
		r >= 0x1f1e6 && r <= 0x1f1ff,
		r >= 0x1f300 && r <= 0x1faff:
		return true
	default:
		return false
	}
}
