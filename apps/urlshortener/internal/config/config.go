package config

import "github.com/kelseyhightower/envconfig"

type Config struct {
	Port           string   `envconfig:"PORT" default:"8080"`
	DatabaseURL    string   `envconfig:"DATABASE_URL" required:"true"`
	BaseURL        string   `envconfig:"BASE_URL" default:"http://localhost:8080"`
	AllowedOrigins []string `envconfig:"ALLOWED_ORIGINS" default:"http://localhost:3000,http://localhost:5173,http://localhost:8081"`
}

func Load() (*Config, error) {
	var c Config
	return &c, envconfig.Process("", &c)
}
