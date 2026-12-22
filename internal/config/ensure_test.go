package config

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureRepoDir_creates(t *testing.T) {
	base := t.TempDir()
	p := filepath.Join(base, "new-repo")
	got, err := EnsureRepoDir(p)
	if err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(got)
	if err != nil || !st.IsDir() {
		t.Fatalf("expected dir %s: %v", got, err)
	}
	// idempotent
	got2, err := EnsureRepoDir(p)
	if err != nil || got2 != got {
		t.Fatalf("idempotent: %v %q %q", err, got, got2)
	}
}

func TestLoadFromRepo_emptyDownloaders(t *testing.T) {
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "revancedbot.yaml"), []byte("repo_name: t\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFromRepo(repo, t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.DownloaderOrder) != 0 {
		t.Fatalf("want empty downloaders so DefaultOrder applies, got %v", cfg.DownloaderOrder)
	}
}

func TestLoadFromRepo_missingYAMLUsesDefaults(t *testing.T) {
	repo := t.TempDir()
	cfg, err := LoadFromRepo(repo, t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RepoName == "" {
		t.Fatal("expected default repo_name")
	}
}

func TestLoadFromRepoRequired_missingYAML(t *testing.T) {
	repo := t.TempDir()
	_, err := LoadFromRepoRequired(repo, t.TempDir(), "")
	if err == nil {
		t.Fatal("expected error for missing authority doc")
	}
	if !errors.Is(err, ErrMissingAuthorityDoc) {
		t.Fatalf("want ErrMissingAuthorityDoc, got %v", err)
	}
}

func TestLoadFromRepoRequired_present(t *testing.T) {
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "revancedbot.yaml"), []byte("repo_name: present\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFromRepoRequired(repo, t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RepoName != "present" {
		t.Fatalf("RepoName=%q want present", cfg.RepoName)
	}
}

func TestLoadFromRepoRequired_configOverride(t *testing.T) {
	repo := t.TempDir()
	other := filepath.Join(t.TempDir(), "custom.yaml")
	if err := os.WriteFile(other, []byte("repo_name: custom\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFromRepoRequired(repo, t.TempDir(), other)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RepoName != "custom" {
		t.Fatalf("RepoName=%q want custom", cfg.RepoName)
	}
}

func TestEnsureRepoDir_rejectsFile(t *testing.T) {
	base := t.TempDir()
	p := filepath.Join(base, "file")
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureRepoDir(p); err == nil {
		t.Fatal("expected error for file path")
	}
}

func TestConfig_LogLevelOrDefault(t *testing.T) {
	t.Parallel()
	var none *Config
	if got := none.LogLevelOrDefault(); got != "info" {
		t.Fatalf("nil Config LogLevelOrDefault=%q, want info", got)
	}
	if got := (&Config{}).LogLevelOrDefault(); got != "info" {
		t.Fatalf("empty LogLevelOrDefault=%q, want info", got)
	}
	if got := (&Config{LogLevel: "debug"}).LogLevelOrDefault(); got != "debug" {
		t.Fatalf("LogLevelOrDefault=%q, want debug", got)
	}
}

func TestParseLogLevel(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		in      string
		want    slog.Level
		wantErr bool
	}{
		{name: "empty", in: "", want: slog.LevelInfo},
		{name: "spaces", in: "  ", want: slog.LevelInfo},
		{name: "debug", in: "debug", want: slog.LevelDebug},
		{name: "info", in: "info", want: slog.LevelInfo},
		{name: "warn", in: "warn", want: slog.LevelWarn},
		{name: "error", in: "error", want: slog.LevelError},
		{name: "DEBUG", in: "DEBUG", want: slog.LevelDebug},
		{name: "padded", in: "  warn  ", want: slog.LevelWarn},
		{name: "invalid", in: "verbose", wantErr: true},
		{name: "warning", in: "warning", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParseLogLevel(tt.in)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseLogLevel(%q) err=nil, want error", tt.in)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseLogLevel(%q) err=%v", tt.in, err)
			}
			if got != tt.want {
				t.Fatalf("ParseLogLevel(%q)=%v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestLoadFromRepo_logLevelDefault(t *testing.T) {
	repo := t.TempDir()
	cfg, err := LoadFromRepo(repo, t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.LogLevel != "info" {
		t.Fatalf("LogLevel=%q, want info", cfg.LogLevel)
	}
}

func TestLoadFromRepo_maxAPKSizeDefault(t *testing.T) {
	repo := t.TempDir()
	cfg, err := LoadFromRepo(repo, t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MaxAPKSizeMB != DefaultMaxAPKSizeMB {
		t.Fatalf("MaxAPKSizeMB=%d, want %d", cfg.MaxAPKSizeMB, DefaultMaxAPKSizeMB)
	}
	if got := cfg.MaxAPKSizeBytes(); got != 100_000_000 {
		t.Fatalf("MaxAPKSizeBytes=%d, want 100000000", got)
	}
}

func TestLoadFromRepo_maxAPKSizeFromYAML(t *testing.T) {
	repo := t.TempDir()
	path := filepath.Join(repo, "revancedbot.yaml")
	if err := os.WriteFile(path, []byte("max_apk_size_mb: 250\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFromRepo(repo, t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MaxAPKSizeMB != 250 {
		t.Fatalf("MaxAPKSizeMB=%d, want 250", cfg.MaxAPKSizeMB)
	}
	if got := cfg.MaxAPKSizeBytes(); got != 250_000_000 {
		t.Fatalf("MaxAPKSizeBytes=%d, want 250000000", got)
	}
}

func TestLoadFromRepo_maxAPKSizeDisabled(t *testing.T) {
	for _, val := range []string{"0", "-1"} {
		t.Run(val, func(t *testing.T) {
			repo := t.TempDir()
			path := filepath.Join(repo, "revancedbot.yaml")
			if err := os.WriteFile(path, []byte("max_apk_size_mb: "+val+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			cfg, err := LoadFromRepo(repo, t.TempDir(), "")
			if err != nil {
				t.Fatal(err)
			}
			if got := cfg.MaxAPKSizeBytes(); got != 0 {
				t.Fatalf("MaxAPKSizeBytes=%d, want 0 (disabled)", got)
			}
		})
	}
}

func TestConfig_MaxAPKSizeBytes(t *testing.T) {
	t.Parallel()
	var nilCfg *Config
	tests := []struct {
		name string
		cfg  *Config
		want int64
	}{
		{name: "nil uses default", cfg: nilCfg, want: 100_000_000},
		{name: "default", cfg: &Config{MaxAPKSizeMB: DefaultMaxAPKSizeMB}, want: 100_000_000},
		{name: "custom", cfg: &Config{MaxAPKSizeMB: 250}, want: 250_000_000},
		{name: "zero disables", cfg: &Config{MaxAPKSizeMB: 0}, want: 0},
		{name: "negative disables", cfg: &Config{MaxAPKSizeMB: -1}, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.cfg.MaxAPKSizeBytes(); got != tt.want {
				t.Fatalf("MaxAPKSizeBytes()=%d, want %d", got, tt.want)
			}
		})
	}
}

func TestLoadFromRepo_logLevelFromYAML(t *testing.T) {
	repo := t.TempDir()
	path := filepath.Join(repo, "revancedbot.yaml")
	if err := os.WriteFile(path, []byte("log_level: debug\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFromRepo(repo, t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.LogLevel != "debug" {
		t.Fatalf("LogLevel=%q, want debug", cfg.LogLevel)
	}
}
