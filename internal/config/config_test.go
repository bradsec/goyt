package config

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.MaxConcurrentDownloads != 3 {
		t.Errorf("Expected MaxConcurrentDownloads to be 3, got %d", cfg.MaxConcurrentDownloads)
	}

	if cfg.Port != 3000 {
		t.Errorf("Expected Port to be 3000, got %d", cfg.Port)
	}

	if cfg.DefaultVideoFormat != "mp4" {
		t.Errorf("Expected DefaultVideoFormat to be 'mp4', got '%s'", cfg.DefaultVideoFormat)
	}

	if cfg.DefaultAudioFormat != "mp3" {
		t.Errorf("Expected DefaultAudioFormat to be 'mp3', got '%s'", cfg.DefaultAudioFormat)
	}
	if cfg.DefaultAudio != "stereo" || cfg.DefaultVideoRange != "sdr" {
		t.Errorf("audio/range defaults = %q/%q", cfg.DefaultAudio, cfg.DefaultVideoRange)
	}
}

func TestAudioRangeConfigValidation(t *testing.T) {
	for _, tc := range []struct {
		audio, videoRange string
		valid             bool
	}{
		{"stereo", "sdr", true}, {"surround", "hdr", true},
		{"mono", "sdr", false}, {"stereo", "dolby", false},
	} {
		cfg := DefaultConfig()
		cfg.DefaultAudio, cfg.DefaultVideoRange = tc.audio, tc.videoRange
		if got := cfg.Validate() == nil; got != tc.valid {
			t.Errorf("audio/range %q/%q valid=%v, want %v", tc.audio, tc.videoRange, got, tc.valid)
		}
	}
}

func TestOldConfigAudioRangeDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"port":3000}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DefaultAudio != "stereo" || cfg.DefaultVideoRange != "sdr" {
		t.Errorf("legacy config defaults = %q/%q", cfg.DefaultAudio, cfg.DefaultVideoRange)
	}
}

func TestConfigValidation(t *testing.T) {
	tests := []struct {
		name    string
		config  Config
		wantErr bool
	}{
		{
			name:    "valid config",
			config:  *DefaultConfig(),
			wantErr: false,
		},
		{
			name: "empty download path",
			config: Config{
				DownloadPath:           "",
				MaxConcurrentDownloads: 3,
				Port:                   3000,
			},
			wantErr: true,
		},
		{
			name: "invalid concurrent downloads",
			config: Config{
				DownloadPath:           "/tmp/test",
				MaxConcurrentDownloads: 0,
				Port:                   3000,
			},
			wantErr: true,
		},
		{
			name: "invalid port",
			config: Config{
				DownloadPath:           "/tmp/test",
				MaxConcurrentDownloads: 3,
				Port:                   0,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Config.Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestConfigSaveLoad(t *testing.T) {
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "test_config.json")

	originalConfig := DefaultConfig()
	originalConfig.Port = 9090
	originalConfig.MaxConcurrentDownloads = 5

	// Save config
	if err := originalConfig.Save(configPath); err != nil {
		t.Fatalf("Failed to save config: %v", err)
	}

	// Load config
	loadedConfig, err := Load(configPath)
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	if loadedConfig.Port != 9090 {
		t.Errorf("Expected Port to be 9090, got %d", loadedConfig.Port)
	}

	if loadedConfig.MaxConcurrentDownloads != 5 {
		t.Errorf("Expected MaxConcurrentDownloads to be 5, got %d", loadedConfig.MaxConcurrentDownloads)
	}
}

func TestAuthEnabled(t *testing.T) {
	t.Setenv("WEBUI_PASSWORD", "")
	cfg := DefaultConfig()
	if cfg.AuthEnabled() {
		t.Error("expected auth disabled with no hash and no env")
	}
	cfg.WebUIPasswordHash = "pbkdf2-sha256$600000$abc$def"
	if !cfg.AuthEnabled() {
		t.Error("expected auth enabled when hash set")
	}
	cfg.WebUIPasswordHash = ""
	t.Setenv("WEBUI_PASSWORD", "secret")
	if !cfg.AuthEnabled() {
		t.Error("expected auth enabled when WEBUI_PASSWORD set")
	}
}

func TestResolveSessionSecret(t *testing.T) {
	cfg := DefaultConfig()
	s1 := cfg.ResolveSessionSecret()
	if len(s1) != 32 {
		t.Fatalf("expected 32-byte secret, got %d", len(s1))
	}
	s1b := DefaultConfig().ResolveSessionSecret()
	if bytes.Equal(s1, s1b) {
		t.Error("expected two ephemeral secrets to differ")
	}
	cfg.SessionSecret = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=" // 32 zero bytes, base64
	s2 := cfg.ResolveSessionSecret()
	if !bytes.Equal(s2, make([]byte, 32)) {
		t.Fatalf("expected persisted secret to equal 32 zero bytes, got %x", s2)
	}
}

func TestLoadNonExistentConfig(t *testing.T) {
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "nonexistent.json")

	config, err := Load(configPath)
	if err != nil {
		t.Fatalf("Expected Load to create default config, got error: %v", err)
	}

	if config.Port != 3000 {
		t.Errorf("Expected default port 3000, got %d", config.Port)
	}

	// Check that file was created
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		t.Error("Expected config file to be created")
	}
}

// A failed save must leave the previous config intact: it holds the password
// hash and session secret, and goyt refuses to start on a truncated file.
func TestSaveReplacesConfigAtomically(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	cfg := DefaultConfig()
	if err := cfg.Save(path); err != nil {
		t.Fatal(err)
	}
	before, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer before.Close()

	cfg.Port = 4000
	if err := cfg.Save(path); err != nil {
		t.Fatal(err)
	}
	// The old file, still open here, was replaced rather than rewritten.
	old := new(bytes.Buffer)
	if _, err := old.ReadFrom(before); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(old.Bytes(), []byte(`"port": 3000`)) {
		t.Fatalf("previous config was rewritten in place: %s", old)
	}
	if got, err := Load(path); err != nil || got.Port != 4000 {
		t.Fatalf("Load = %+v, %v; want port 4000", got, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("directory holds %v, %v; want only config.json", entries, err)
	}
}

func TestSaveKeepsConfigSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real.json")
	link := filepath.Join(dir, "config.json")
	if err := DefaultConfig().Save(target); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	cfg := DefaultConfig()
	cfg.Port = 4000
	if err := cfg.Save(link); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("config symlink was replaced: %v, %v", info, err)
	}
	if got, err := Load(target); err != nil || got.Port != 4000 {
		t.Fatalf("symlink target = %+v, %v; want port 4000", got, err)
	}
}

func TestSaveThroughDanglingSymlinkCreatesTarget(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real.json")
	link := filepath.Join(dir, "config.json")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := DefaultConfig().Save(link); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("symlink target was not created: %v", err)
	}
}
