package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/BurntSushi/toml"
)

type Config struct {
	Clash   ClashConfig `toml:"clash"`
	Score   ScoreConfig `toml:"score"`
	Targets []Target    `toml:"targets"`
}

type ClashConfig struct {
	Controller string `toml:"controller"`
	Secret     string `toml:"secret"`
	Proxy      string `toml:"proxy"`
}

type ScoreConfig struct {
	ConnectivityWeight float64 `toml:"connectivity_weight"`
	LatencyWeight      float64 `toml:"latency_weight"`
	ThroughputWeight   float64 `toml:"throughput_weight"`
	StabilityWeight    float64 `toml:"stability_weight"`
}

type Target struct {
	Name         string  `toml:"name"`
	Kind         string  `toml:"kind"`
	URL          string  `toml:"url"`
	Method       string  `toml:"method"`
	Timeout      string  `toml:"timeout"`
	Weight       float64 `toml:"weight"`
	ExpectStatus []int   `toml:"expect_status"`
	Bytes        int64   `toml:"bytes"`
}

func Default() Config {
	return Config{
		Clash: ClashConfig{
			Controller: "http://127.0.0.1:9090",
			Proxy:      "http://127.0.0.1:7890",
		},
		Score: ScoreConfig{
			ConnectivityWeight: 0.45,
			LatencyWeight:      0.30,
			ThroughputWeight:   0.20,
			StabilityWeight:    0.05,
		},
		Targets: []Target{
			{Name: "openai", Kind: "http", URL: "https://api.openai.com/v1/models", Method: "GET", Timeout: "8s", Weight: 3, ExpectStatus: []int{200, 401, 403}},
			{Name: "github-api", Kind: "http", URL: "https://api.github.com/rate_limit", Method: "GET", Timeout: "8s", Weight: 2, ExpectStatus: []int{200}},
			{Name: "npm", Kind: "http", URL: "https://registry.npmjs.org/", Method: "GET", Timeout: "8s", Weight: 1.5, ExpectStatus: []int{200}},
			{Name: "cloudflare-download", Kind: "download", URL: "https://speed.cloudflare.com/__down?bytes=25000000", Timeout: "20s", Weight: 1, Bytes: 25000000},
		},
	}
}

func DefaultPath() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".config", "clash-speedtest", "config.toml")
	}
	return filepath.Join(".config", "clash-speedtest", "config.toml")
}

func Load(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		path = DefaultPath()
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return cfg, cfg.Validate()
	}
	if _, err := toml.DecodeFile(path, &cfg); err != nil {
		return Config{}, err
	}
	return cfg, cfg.Validate()
}

func WriteDefault(path string) error {
	if path == "" {
		path = DefaultPath()
	}
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("config already exists: %s", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	return toml.NewEncoder(f).Encode(Default())
}

func (c Config) Validate() error {
	if c.Clash.Proxy == "" {
		return errors.New("clash proxy is required")
	}
	if c.Score.ConnectivityWeight < 0 || c.Score.LatencyWeight < 0 || c.Score.ThroughputWeight < 0 || c.Score.StabilityWeight < 0 {
		return errors.New("score weights must be non-negative")
	}
	if len(c.Targets) == 0 {
		return errors.New("at least one target is required")
	}
	for _, target := range c.Targets {
		if target.Name == "" {
			return errors.New("target name is required")
		}
		if target.URL == "" {
			return fmt.Errorf("target %q url is required", target.Name)
		}
		if target.Kind != "http" && target.Kind != "download" {
			return fmt.Errorf("target %q unsupported target kind %q", target.Name, target.Kind)
		}
		if _, err := target.TimeoutDuration(); err != nil {
			return fmt.Errorf("target %q invalid timeout: %w", target.Name, err)
		}
	}
	return nil
}

func (t Target) TimeoutDuration() (time.Duration, error) {
	if t.Timeout == "" {
		return 10 * time.Second, nil
	}
	return time.ParseDuration(t.Timeout)
}
