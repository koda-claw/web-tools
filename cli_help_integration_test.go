package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCLIHelpDescribesOptionalProvidersWithoutLoadingConfig(t *testing.T) {
	bin := buildCLITestBinary(t)
	envFile := filepath.Join(t.TempDir(), "invalid.env")
	require.NoError(t, os.WriteFile(envFile, []byte("invalid line\n"), 0600))
	env := map[string]string{"WEB_TOOLS_ENV": envFile}

	root, stderr := runCLI(t, bin, []string{"--help"}, env)
	assert.Empty(t, stderr)
	assert.Contains(t, root, "require no API key")
	assert.Contains(t, root, "may incur charges")

	for _, command := range []string{"web-search", "web-reader"} {
		t.Run(command, func(t *testing.T) {
			out, stderr := runCLI(t, bin, []string{command, "--help"}, env)
			assert.Empty(t, stderr)
			assert.Contains(t, out, "DEEPSEEK_API_KEY")
			assert.Contains(t, out, "NEWAPI_API_KEY")
			assert.Contains(t, out, "--provider deepseek --json")
			assert.Contains(t, out, "--provider deepseek-newapi --json")
			assert.Contains(t, out, "config provider list --config ./web-tools.json")
		})
	}
}
