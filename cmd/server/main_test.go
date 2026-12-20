package main

import (
	"flag"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadConfig(t *testing.T) {
	t.Chdir(t.TempDir())
	load := func(args ...string) error {
		cfg, err := loadConfig(flag.NewFlagSet("server", flag.ContinueOnError), args)
		if err == nil {
			require.NotNil(t, cfg)
		}
		return err
	}
	require.NoError(t, load())
	require.ErrorIs(t, load("-config=config.yaml"), os.ErrNotExist)
	require.ErrorIs(t, load("-config", "other.yaml"), os.ErrNotExist)
	require.Error(t, load("-config", "."))
	require.NoError(t, os.WriteFile("config.yaml", []byte("game: ["), 0600))
	require.Error(t, load())
	require.Error(t, load("-config=config.yaml"))
	require.NoError(t, os.WriteFile("config.yaml", []byte("server: {}"), 0600))
	require.NoError(t, load("-config=config.yaml"))
}
