package detect

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"clash-speedtest/internal/clash"
)

func Controller(ctx context.Context, candidates []string) (string, error) {
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		probeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		_, err := clash.New(candidate, "", &http.Client{Timeout: 2 * time.Second}).Groups(probeCtx)
		cancel()
		if err == nil {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("no working Clash controller found")
}

func Proxy(ctx context.Context, candidates []string, targetURL string) (string, error) {
	if targetURL == "" {
		targetURL = "https://api.github.com/rate_limit"
	}
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		if proxyURL, err := url.Parse(candidate); err == nil {
			client := &http.Client{
				Timeout:   3 * time.Second,
				Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)},
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
			if err != nil {
				continue
			}
			res, err := client.Do(req)
			if err == nil {
				io.CopyN(io.Discard, res.Body, 1024)
				res.Body.Close()
				if res.StatusCode >= 200 && res.StatusCode < 500 {
					return candidate, nil
				}
			}
			if tcpReachable(ctx, proxyURL.Host) {
				return candidate, nil
			}
		}
	}
	return "", fmt.Errorf("no working Clash proxy found")
}

func tcpReachable(ctx context.Context, address string) bool {
	if address == "" {
		return false
	}
	dialCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(dialCtx, "tcp", address)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}
