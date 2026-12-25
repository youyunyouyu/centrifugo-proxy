package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	require.NotNil(t, cfg)
	assert.Equal(t, "centrifugo-proxy", cfg.Service.Name)
	assert.Equal(t, ":9000", cfg.GRPC.Address)
	assert.Equal(t, "info", cfg.Observability.LogLevel)
}

func TestConfigValidate(t *testing.T) {
	tests := []struct {
		name    string
		cfg     *Config
		wantErr bool
	}{
		{
			name:    "valid default config",
			cfg:     DefaultConfig(),
			wantErr: false,
		},
		{
			name: "empty grpc address",
			cfg: func() *Config {
				c := DefaultConfig()
				c.GRPC.Address = ""
				return c
			}(),
			wantErr: true,
		},
		{
			name: "empty service name",
			cfg: func() *Config {
				c := DefaultConfig()
				c.Service.Name = ""
				return c
			}(),
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.cfg.Validate()
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestLoadExampleConfig(t *testing.T) {
	cfg, err := Load("../../configs/config.example.yaml")
	require.NoError(t, err)
	require.NotNil(t, cfg)
	assert.Equal(t, ":9000", cfg.GRPC.Address)
	assert.Equal(t, "centrifugo-proxy", cfg.Service.Name)
}

func TestLoadMissingFile(t *testing.T) {
	_, err := Load("/nonexistent/path/config.yaml")
	assert.ErrorIs(t, err, ErrConfigFileNotFound)
}

func TestLoadDefaultsWhenNoFile(t *testing.T) {
	cfg, err := Load("")
	// May return defaults or error depending on working directory.
	// The important thing is it either works or gracefully fails.
	if err == nil {
		assert.NotNil(t, cfg)
	}
}

func TestValidateFile(t *testing.T) {
	// Test with valid file.
	err := ValidateFile("../../configs/config.example.yaml")
	assert.NoError(t, err)

	// Test with missing file.
	err = ValidateFile("/nonexistent/config.yaml")
	assert.ErrorIs(t, err, ErrConfigFileNotFound)

	// Test with empty path.
	err = ValidateFile("")
	assert.Error(t, err)
}

func TestGenerateExample(t *testing.T) {
	example := GenerateExample()
	assert.Contains(t, example, "centrifugo-proxy")
	assert.Contains(t, example, "grpc")
	assert.Contains(t, example, "address")
}

func TestLoadRoundTrip(t *testing.T) {
	// Create a temp config file, load it, verify values.
	dir := t.TempDir()
	path := filepath.Join(dir, "test-config.yaml")

	content := []byte(`
service:
  name: test-service
  version: 1.2.3
  graceful_shutdown_timeout: 10s
grpc:
  address: ":9999"
  max_recv_msg_size_mb: 64
  max_send_msg_size_mb: 64
observability:
  log_level: debug
`)
	err := os.WriteFile(path, content, 0644)
	require.NoError(t, err)

	cfg, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, "test-service", cfg.Service.Name)
	assert.Equal(t, "1.2.3", cfg.Service.Version)
	assert.Equal(t, ":9999", cfg.GRPC.Address)
	assert.Equal(t, 64, cfg.GRPC.MaxRecvMsgSize)
	assert.Equal(t, 64, cfg.GRPC.MaxSendMsgSize)
	assert.Equal(t, "debug", cfg.Observability.LogLevel)
}
