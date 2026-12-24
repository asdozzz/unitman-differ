package config

import "testing"

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(nil, func(string) string { return "" })
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Dir != "." || cfg.Host != "127.0.0.1" || cfg.Port != 8080 {
		t.Fatalf("Load() = %+v, want dir=. host=127.0.0.1 port=8080", cfg)
	}
	if got := cfg.Addr(); got != "127.0.0.1:8080" {
		t.Fatalf("Addr() = %q, want 127.0.0.1:8080", got)
	}
}

func TestLoadEnv(t *testing.T) {
	env := map[string]string{
		"UNITMAN_DIR":  "/workspace",
		"UNITMAN_HOST": "0.0.0.0",
		"UNITMAN_PORT": "9090",
	}
	cfg, err := Load(nil, func(key string) string { return env[key] })
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Dir != "/workspace" || cfg.Host != "0.0.0.0" || cfg.Port != 9090 {
		t.Fatalf("Load() = %+v, want env values", cfg)
	}
}

func TestLoadFlagsOverrideEnv(t *testing.T) {
	env := map[string]string{
		"UNITMAN_DIR":  "/workspace",
		"UNITMAN_HOST": "0.0.0.0",
		"UNITMAN_PORT": "9090",
	}
	args := []string{"--dir", "/flags", "--host", "10.0.0.1", "--port", "7070"}
	cfg, err := Load(args, func(key string) string { return env[key] })
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Dir != "/flags" || cfg.Host != "10.0.0.1" || cfg.Port != 7070 {
		t.Fatalf("Load() = %+v, want flag values", cfg)
	}
}

func TestLoadRejectsBadPort(t *testing.T) {
	tests := []struct {
		name string
		args []string
		env  map[string]string
	}{
		{name: "flag zero", args: []string{"--port", "0"}},
		{name: "flag too large", args: []string{"--port", "70000"}},
		{name: "flag not a number", args: []string{"--port", "abc"}},
		{name: "env not a number", env: map[string]string{"UNITMAN_PORT": "abc"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(tt.args, func(key string) string { return tt.env[key] })
			if err == nil {
				t.Fatal("Load() error = nil, want error")
			}
		})
	}
}
