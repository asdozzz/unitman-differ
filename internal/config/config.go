package config

import (
	"flag"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
)

// Config holds the runtime settings of unitman-differ.
type Config struct {
	Dir  string
	Host string
	Port int
}

// Addr returns the host:port address the HTTP server should listen on.
func (c Config) Addr() string {
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

// Load resolves settings from defaults, environment variables and CLI flags.
// Flags take precedence over environment variables, and environment variables
// take precedence over built-in defaults.
func Load(args []string, getenv func(string) string) (Config, error) {
	cfg := Config{Dir: ".", Host: "127.0.0.1", Port: 8080}

	if v := getenv("UNITMAN_DIR"); v != "" {
		cfg.Dir = v
	}
	if v := getenv("UNITMAN_HOST"); v != "" {
		cfg.Host = v
	}
	var envPortErr error
	if v := getenv("UNITMAN_PORT"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil {
			envPortErr = fmt.Errorf("invalid UNITMAN_PORT %q: %w", v, err)
		} else {
			cfg.Port = p
		}
	}

	fs := flag.NewFlagSet("unitman-differ", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&cfg.Dir, "dir", cfg.Dir, "directory to browse")
	fs.StringVar(&cfg.Host, "host", cfg.Host, "host to listen on")
	fs.IntVar(&cfg.Port, "port", cfg.Port, "port to listen on")
	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}

	portSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "port" {
			portSet = true
		}
	})
	if !portSet && envPortErr != nil {
		return Config{}, envPortErr
	}

	if strings.TrimSpace(cfg.Dir) == "" {
		return Config{}, fmt.Errorf("directory must not be empty")
	}
	if strings.TrimSpace(cfg.Host) == "" {
		return Config{}, fmt.Errorf("host must not be empty")
	}
	if cfg.Port < 1 || cfg.Port > 65535 {
		return Config{}, fmt.Errorf("port must be between 1 and 65535, got %d", cfg.Port)
	}
	return cfg, nil
}
