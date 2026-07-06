package config

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server    ServerConfig    `yaml:"server"`
	Watcher   WatcherConfig   `yaml:"watcher"`
	Dedup     DedupConfig     `yaml:"dedup"`
	Harvester HarvesterConfig `yaml:"harvester"`
	AI        AIConfig        `yaml:"ai"`
	Notify    NotifyConfig    `yaml:"notify"`
	Pipeline  PipelineConfig  `yaml:"pipeline"`
}

type ServerConfig struct {
	Addr string `yaml:"addr"`
}

type WatcherConfig struct {
	Namespaces     []string      `yaml:"namespaces"`
	SeverityFilter []string      `yaml:"severityFilter"`
	ResyncPeriod   time.Duration `yaml:"resyncPeriod"`
}

type DedupConfig struct {
	Window     time.Duration `yaml:"window"`
	Cooldown   time.Duration `yaml:"cooldown"`
	MaxEntries int           `yaml:"maxEntries"`
}

type HarvesterConfig struct {
	LogTailLines    int64            `yaml:"logTailLines"`
	LogFilterRegex  string           `yaml:"logFilterRegex"`
	MaxContextBytes int              `yaml:"maxContextBytes"`
	Timeout         time.Duration    `yaml:"timeout"`
	Prometheus      PrometheusConfig `yaml:"prometheus"`
}

type PrometheusConfig struct {
	Enabled bool   `yaml:"enabled"`
	URL     string `yaml:"url"`
}

type AIConfig struct {
	Provider string        `yaml:"provider"`
	Model    string        `yaml:"model"`
	APIKey   string        `yaml:"apiKey"`
	BaseURL  string        `yaml:"baseUrl"`
	Timeout  time.Duration `yaml:"timeout"`
}

type NotifyConfig struct {
	Feishu FeishuConfig `yaml:"feishu"`
}

type FeishuConfig struct {
	Enabled    bool   `yaml:"enabled"`
	WebhookURL string `yaml:"webhookUrl"`
}

type PipelineConfig struct {
	Workers         int `yaml:"workers"`
	EventBufferSize int `yaml:"eventBufferSize"`
}

func Default() *Config {
	return &Config{
		Server: ServerConfig{Addr: ":8080"},
		Watcher: WatcherConfig{
			SeverityFilter: []string{"Warning"},
			ResyncPeriod:   30 * time.Second,
		},
		Dedup: DedupConfig{
			Window:     10 * time.Second,
			Cooldown:   5 * time.Minute,
			MaxEntries: 10000,
		},
		Harvester: HarvesterConfig{
			LogTailLines:    100,
			LogFilterRegex:  `(?i)(error|exception|fatal|panic|exit code [1-9])`,
			MaxContextBytes: 8192,
			Timeout:         15 * time.Second,
			Prometheus: PrometheusConfig{
				Enabled: false,
				URL:     "http://prometheus:9090",
			},
		},
		AI: AIConfig{
			Provider: "deepseek",
			Model:    "deepseek-v4-flash",
			BaseURL:  "https://api.deepseek.com",
			Timeout:  30 * time.Second,
		},
		Notify: NotifyConfig{
			Feishu: FeishuConfig{Enabled: true},
		},
		Pipeline: PipelineConfig{
			Workers:         5,
			EventBufferSize: 100,
		},
	}
}

func Load(path string) (*Config, error) {
	cfg := Default()

	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read config: %w", err)
		}
		if err := yaml.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("parse config: %w", err)
		}
	}

	applyEnvOverrides(cfg)
	return cfg, nil
}

func applyEnvOverrides(cfg *Config) {
	if v := os.Getenv("AI_API_KEY"); v != "" {
		cfg.AI.APIKey = v
	}
	if v := os.Getenv("FEISHU_WEBHOOK_URL"); v != "" {
		cfg.Notify.Feishu.WebhookURL = v
	}
	if v := os.Getenv("SERVER_ADDR"); v != "" {
		cfg.Server.Addr = v
	}
}
