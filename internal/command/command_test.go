package command

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVersionCommand(t *testing.T) {
	Version = "1.0.0-test"
	rootCmd := NewRootCommand()

	// Capture stdout since version uses fmt.Printf.
	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	require.NoError(t, err)
	os.Stdout = w

	rootCmd.SetOut(w)
	rootCmd.SetErr(w)
	rootCmd.SetArgs([]string{"version"})

	err = rootCmd.Execute()
	_ = w.Close()
	os.Stdout = oldStdout
	assert.NoError(t, err)

	var buf bytes.Buffer
	_, _ = buf.ReadFrom(r)
	assert.Contains(t, buf.String(), "centrifugo-proxy version 1.0.0-test")
}

func TestConfigInitCommand(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "generated.yaml")

	rootCmd := NewRootCommand()
	rootCmd.SetArgs([]string{"config", "init", "--output", outPath})

	err := rootCmd.Execute()
	assert.NoError(t, err)

	data, err := os.ReadFile(outPath)
	assert.NoError(t, err)
	assert.Contains(t, string(data), "centrifugo-proxy")
}

func TestConfigValidateCommand(t *testing.T) {
	rootCmd := NewRootCommand()
	rootCmd.SetArgs([]string{"config", "validate", "--config", "../../configs/config.example.yaml"})

	err := rootCmd.Execute()
	assert.NoError(t, err)
}

func TestConfigValidateInvalidFile(t *testing.T) {
	rootCmd := NewRootCommand()
	rootCmd.SetArgs([]string{"config", "validate", "--config", "/nonexistent/config.yaml"})

	err := rootCmd.Execute()
	assert.Error(t, err)
}

func TestRootHelp(t *testing.T) {
	buf := new(bytes.Buffer)
	rootCmd := NewRootCommand()
	rootCmd.SetOut(buf)
	rootCmd.SetArgs([]string{"--help"})

	err := rootCmd.Execute()
	assert.NoError(t, err)
	output := buf.String()
	assert.Contains(t, output, "centrifugo-proxy")
	assert.Contains(t, output, "serve")
	assert.Contains(t, output, "version")
	assert.Contains(t, output, "config")
}

func TestServeHelp(t *testing.T) {
	buf := new(bytes.Buffer)
	rootCmd := NewRootCommand()
	rootCmd.SetOut(buf)
	rootCmd.SetArgs([]string{"serve", "--help"})

	err := rootCmd.Execute()
	assert.NoError(t, err)
	assert.True(t, strings.Contains(buf.String(), "config") || strings.Contains(buf.String(), "-c"))
}
