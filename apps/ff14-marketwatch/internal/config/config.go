package config

import (
	"github.com/joho/godotenv"
	"github.com/kelseyhightower/envconfig"
)

type Config struct {
	Port                 string  `envconfig:"PORT" default:"8081"`
	DatabaseURL          string  `envconfig:"DATABASE_URL"`
	UniversalisBaseURL   string  `envconfig:"UNIVERSALIS_BASE_URL" default:"https://universalis.app"`
	UniversalisUserAgent string  `envconfig:"UNIVERSALIS_USER_AGENT" required:"true"`
	UniversalisRPS       float64 `envconfig:"UNIVERSALIS_RPS" default:"20"`
	UniversalisBurst     int     `envconfig:"UNIVERSALIS_BURST" default:"5"`
	AdminToken           string  `envconfig:"ADMIN_TOKEN" default:"dev-admin-token"`
	WikiBaseURL          string  `envconfig:"WIKI_BASE_URL" default:"https://ff14.huijiwiki.com"`
	WikiUserAgent        string  `envconfig:"WIKI_USER_AGENT" required:"true"`
	WikiRPS              float64 `envconfig:"WIKI_RPS" default:"1"`
}

func Load() (*Config, error) {
	_ = godotenv.Load()
	var c Config
	if err := envconfig.Process("", &c); err != nil {
		return nil, err
	}
	return &c, nil
}
