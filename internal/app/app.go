package app

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"clash-speedtest/internal/clash"
	"clash-speedtest/internal/config"
	"clash-speedtest/internal/measure"
	"clash-speedtest/internal/score"
)

type Clash interface {
	Groups(ctx context.Context) ([]clash.Group, error)
	Group(ctx context.Context, name string) (clash.Group, error)
	Select(ctx context.Context, groupName, nodeName string) error
}

type Measurer interface {
	Run(ctx context.Context, targets []measure.Target) ([]measure.TargetResult, error)
}

func Current(ctx context.Context, cfg config.Config, measurer Measurer) ([]score.NodeResult, error) {
	results, err := measurer.Run(ctx, targetsFromConfig(cfg))
	node := score.NodeResult{NodeName: "current", Targets: results}
	if err != nil {
		node.Failures = append(node.Failures, err.Error())
	}
	node = score.Calculate(node, weightsFromConfig(cfg))
	return []score.NodeResult{node}, nil
}

func Groups(ctx context.Context, client Clash) ([]clash.Group, error) {
	return client.Groups(ctx)
}

func Group(ctx context.Context, cfg config.Config, client Clash, measurerFactory func(node string) Measurer, groupName string, cooldown time.Duration) ([]score.NodeResult, []string, error) {
	return GroupWithProgress(ctx, cfg, client, measurerFactory, groupName, cooldown, nil)
}

func GroupWithProgress(ctx context.Context, cfg config.Config, client Clash, measurerFactory func(node string) Measurer, groupName string, cooldown time.Duration, progress func(current, total int, node string)) ([]score.NodeResult, []string, error) {
	group, err := client.Group(ctx, groupName)
	if err != nil {
		return nil, nil, err
	}
	return groupWithOptions(ctx, cfg, client, measurerFactory, groupName, group.Now, group.Options, cooldown, progress)
}

func GroupWithOptions(ctx context.Context, cfg config.Config, client Clash, measurerFactory func(node string) Measurer, groupName string, options []string, cooldown time.Duration, progress func(current, total int, node string)) ([]score.NodeResult, []string, error) {
	group, err := client.Group(ctx, groupName)
	if err != nil {
		return nil, nil, err
	}
	return groupWithOptions(ctx, cfg, client, measurerFactory, groupName, group.Now, options, cooldown, progress)
}

func groupWithOptions(ctx context.Context, cfg config.Config, client Clash, measurerFactory func(node string) Measurer, groupName, original string, options []string, cooldown time.Duration, progress func(current, total int, node string)) ([]score.NodeResult, []string, error) {
	results := make([]score.NodeResult, 0, len(options))
	warnings := []string{}
	var stopped error
	for i, node := range options {
		if err := ctx.Err(); err != nil {
			stopped = err
			break
		}
		if progress != nil {
			progress(i+1, len(options), node)
		}
		if err := client.Select(ctx, groupName, node); err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				stopped = ctxErr
				break
			}
			results = append(results, score.Calculate(score.NodeResult{NodeName: node, Failures: []string{err.Error()}}, weightsFromConfig(cfg)))
			continue
		}
		if cooldown > 0 {
			timer := time.NewTimer(cooldown)
			select {
			case <-ctx.Done():
				timer.Stop()
				stopped = ctx.Err()
			case <-timer.C:
			}
			if stopped != nil {
				break
			}
		}
		targetResults, runErr := measurerFactory(node).Run(ctx, targetsFromConfig(cfg))
		nodeResult := score.NodeResult{NodeName: node, Targets: targetResults}
		if runErr != nil {
			nodeResult.Failures = append(nodeResult.Failures, runErr.Error())
		}
		results = append(results, score.Calculate(nodeResult, weightsFromConfig(cfg)))
		if err := ctx.Err(); err != nil {
			stopped = err
			break
		}
	}
	if original != "" {
		restoreCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := client.Select(restoreCtx, groupName, original); err != nil {
			warnings = append(warnings, "failed to restore original node: "+err.Error())
		}
	}
	score.Sort(results)
	return results, warnings, stopped
}

func FilterOptions(options []string, keyword string) []string {
	keywords := ParseKeywords(keyword)
	if len(keywords) == 0 {
		return append([]string{}, options...)
	}
	filtered := []string{}
	for _, option := range options {
		lowerOption := strings.ToLower(option)
		for _, keyword := range keywords {
			if strings.Contains(lowerOption, keyword) {
				filtered = append(filtered, option)
				break
			}
		}
	}
	return filtered
}

func ParseKeywords(input string) []string {
	input = strings.ReplaceAll(input, "，", ",")
	fields := strings.FieldsFunc(input, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == '\n' || r == '\r'
	})
	keywords := []string{}
	seen := map[string]bool{}
	for _, field := range fields {
		keyword := strings.ToLower(strings.TrimSpace(field))
		if keyword == "" || seen[keyword] {
			continue
		}
		seen[keyword] = true
		keywords = append(keywords, keyword)
	}
	return keywords
}

func targetsFromConfig(cfg config.Config) []measure.Target {
	targets := make([]measure.Target, 0, len(cfg.Targets))
	for _, target := range cfg.Targets {
		timeout, _ := target.TimeoutDuration()
		targets = append(targets, measure.Target{
			Name:         target.Name,
			Kind:         target.Kind,
			URL:          target.URL,
			Method:       target.Method,
			Timeout:      timeout,
			Weight:       target.Weight,
			ExpectStatus: target.ExpectStatus,
			Bytes:        target.Bytes,
		})
	}
	return targets
}

func weightsFromConfig(cfg config.Config) score.Weights {
	return score.Weights{
		Connectivity: cfg.Score.ConnectivityWeight,
		Latency:      cfg.Score.LatencyWeight,
		Throughput:   cfg.Score.ThroughputWeight,
		Stability:    cfg.Score.StabilityWeight,
	}
}

func DefaultMeasurer(proxyURL string) measure.Runner {
	return measure.Runner{ProxyURL: proxyURL}
}

func NewClashClient(cfg config.Config) *clash.Client {
	return clash.New(cfg.Clash.Controller, cfg.Clash.Secret, &http.Client{Timeout: 15 * time.Second})
}

func QueryExitIP(ctx context.Context, proxyURL string) (string, string) {
	results, err := (measure.Runner{ProxyURL: proxyURL}).Run(ctx, []measure.Target{{
		Name: "ipinfo", Kind: "http", URL: "https://ipinfo.io/json", Timeout: 6 * time.Second, ExpectStatus: []int{200},
	}})
	if err != nil || len(results) == 0 || !results[0].Success {
		return "", ""
	}
	return "", ""
}

type ipInfo struct {
	IP      string `json:"ip"`
	Country string `json:"country"`
	Region  string `json:"region"`
	City    string `json:"city"`
}

func DecodeIPInfo(data []byte) (string, string) {
	var info ipInfo
	if err := json.Unmarshal(data, &info); err != nil {
		return "", ""
	}
	region := info.Country
	if info.City != "" {
		region = info.City + " " + region
	}
	return info.IP, region
}
