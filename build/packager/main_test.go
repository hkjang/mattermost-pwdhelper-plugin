package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/stretchr/testify/require"
)

func TestPluginManifestUsesLinuxExecutableFallback(t *testing.T) {
	manifestPath := filepath.Join("..", "..", "plugin.json")
	data, err := os.ReadFile(manifestPath)
	require.NoError(t, err)

	var manifest model.Manifest
	require.NoError(t, json.Unmarshal(data, &manifest))
	require.NoError(t, manifest.IsValid())
	require.NotNil(t, manifest.Server)
	require.Equal(t, "server/dist/plugin-linux-amd64", manifest.Server.Executable)
	require.Equal(t, "server/dist/plugin-linux-amd64", manifest.Server.Executables["linux-amd64"])
}
