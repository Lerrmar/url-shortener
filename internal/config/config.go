package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/joho/godotenv"
	"gopkg.in/yaml.v3"
)

type Config struct {
	HTTPServer struct {
		Address     string        `yaml:"address"`
		Timeout     time.Duration `yaml:"timeout"`
		IdleTimeout time.Duration `yaml:"idle_timeout"`
	} `yaml:"http_server"`
	Postgres struct {
		Host string `yaml:"host"`
		Port int    `yaml:"port"`
	} `yaml:"postgres"`
	AliasLength  int    `yaml:"alias_length"`
	AuthUser     string `yaml:"-"`
	AuthPassword string `yaml:"-"`
	DBName       string `yaml:"-"`
	DBUser       string `yaml:"-"`
	DBPassword   string `yaml:"-"`
}

// root — каталог проекта. В тестах он находится на один уровень выше.
func Load(root string) (Config, error) {
	var cfg Config
	// В Docker переменные уже переданы через env_file, поэтому файла может не быть.
	if err := godotenv.Load(filepath.Join(root, ".env")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return cfg, fmt.Errorf("load .env: %w", err)
	}
	path := os.Getenv("CONFIG_PATH")
	if path == "" {
		return cfg, errors.New("CONFIG_PATH is not set")
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}

	cfg.AuthUser = os.Getenv("AUTH_USER")
	cfg.AuthPassword = os.Getenv("AUTH_PASSWORD")
	cfg.DBName = os.Getenv("POSTGRES_DB")
	cfg.DBUser = os.Getenv("POSTGRES_USER")
	cfg.DBPassword = os.Getenv("POSTGRES_PASSWORD")
	if cfg.AuthUser == "" || cfg.AuthPassword == "" || cfg.DBName == "" || cfg.DBUser == "" || cfg.DBPassword == "" {
		return cfg, errors.New("AUTH_USER, AUTH_PASSWORD, POSTGRES_DB, POSTGRES_USER and POSTGRES_PASSWORD are required")
	}
	if host := os.Getenv("DB_HOST"); host != "" {
		cfg.Postgres.Host = host
	}
	if err := readInt("DB_PORT", &cfg.Postgres.Port); err != nil {
		return cfg, err
	}
	if err := readInt("ALIAS_LENGTH", &cfg.AliasLength); err != nil {
		return cfg, err
	}
	if cfg.Postgres.Port < 1 || cfg.Postgres.Port > 65535 {
		return cfg, errors.New("invalid DB_PORT")
	}
	if cfg.AliasLength < 1 || cfg.AliasLength > 64 {
		return cfg, errors.New("ALIAS_LENGTH must be between 1 and 64")
	}
	if port := os.Getenv("HTTP_PORT"); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return cfg, errors.New("invalid HTTP_PORT")
		}
		host, _, err := net.SplitHostPort(cfg.HTTPServer.Address)
		if err != nil {
			return cfg, err
		}
		cfg.HTTPServer.Address = net.JoinHostPort(host, port)
	}
	return cfg, nil
}

func readInt(name string, target *int) error {
	if value := os.Getenv(name); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("invalid %s", name)
		}
		*target = n
	}
	return nil
}

func (cfg Config) DatabaseURL() string {
	// URL экранирует специальные символы в логине и пароле.
	u := url.URL{Scheme: "postgres", User: url.UserPassword(cfg.DBUser, cfg.DBPassword), Host: net.JoinHostPort(cfg.Postgres.Host, strconv.Itoa(cfg.Postgres.Port)), Path: "/" + cfg.DBName, RawQuery: "sslmode=disable&connect_timeout=5"}
	return u.String()
}
