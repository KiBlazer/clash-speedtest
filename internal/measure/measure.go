package measure

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

type Target struct {
	Name         string
	Kind         string
	URL          string
	Method       string
	Timeout      time.Duration
	Weight       float64
	ExpectStatus []int
	Bytes        int64
}

type TargetResult struct {
	Name        string        `json:"name"`
	Kind        string        `json:"kind"`
	Weight      float64       `json:"weight,omitempty"`
	Success     bool          `json:"success"`
	StatusCode  int           `json:"status_code,omitempty"`
	Duration    time.Duration `json:"duration"`
	Bytes       int64         `json:"bytes,omitempty"`
	BytesPerSec float64       `json:"bytes_per_sec,omitempty"`
	Error       string        `json:"error,omitempty"`
}

type Runner struct {
	ProxyURL string
}

func (r Runner) Run(ctx context.Context, targets []Target) ([]TargetResult, error) {
	client, err := r.client()
	if err != nil {
		return nil, err
	}
	results := make([]TargetResult, 0, len(targets))
	for _, target := range targets {
		results = append(results, runTarget(ctx, client, target))
	}
	return results, nil
}

func (r Runner) client() (*http.Client, error) {
	proxyURL, err := url.Parse(r.ProxyURL)
	if err != nil {
		return nil, fmt.Errorf("invalid proxy url: %w", err)
	}
	return &http.Client{
		Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)},
	}, nil
}

func runTarget(ctx context.Context, client *http.Client, target Target) TargetResult {
	timeout := target.Timeout
	if timeout == 0 {
		timeout = 10 * time.Second
	}
	targetCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	method := target.Method
	if method == "" {
		method = http.MethodGet
	}
	start := time.Now()
	req, err := http.NewRequestWithContext(targetCtx, method, target.URL, nil)
	if err != nil {
		return failed(target, time.Since(start), err)
	}
	res, err := client.Do(req)
	if err != nil {
		return failed(target, time.Since(start), err)
	}
	defer res.Body.Close()

	result := TargetResult{Name: target.Name, Kind: target.Kind, Weight: target.Weight, StatusCode: res.StatusCode}
	if target.Kind == "download" {
		n, copyErr := io.Copy(io.Discard, res.Body)
		result.Duration = time.Since(start)
		result.Bytes = n
		if result.Duration > 0 {
			result.BytesPerSec = float64(n) / result.Duration.Seconds()
		}
		result.Success = copyErr == nil && statusExpected(res.StatusCode, target.ExpectStatus)
		if copyErr != nil {
			result.Error = copyErr.Error()
		} else if !result.Success {
			result.Error = fmt.Sprintf("unexpected status %d", res.StatusCode)
		}
		return result
	}

	_, _ = io.CopyN(io.Discard, res.Body, 64*1024)
	result.Duration = time.Since(start)
	result.Success = statusExpected(res.StatusCode, target.ExpectStatus)
	if !result.Success {
		result.Error = fmt.Sprintf("unexpected status %d", res.StatusCode)
	}
	return result
}

func failed(target Target, duration time.Duration, err error) TargetResult {
	return TargetResult{Name: target.Name, Kind: target.Kind, Weight: target.Weight, Duration: duration, Error: err.Error()}
}

func statusExpected(status int, expected []int) bool {
	if len(expected) == 0 {
		return status >= 200 && status < 300
	}
	for _, want := range expected {
		if status == want {
			return true
		}
	}
	return false
}
