package flags_test

import (
	"mokapi/config/static"
	"mokapi/pkg/cli"
	"mokapi/pkg/cmd/mokapi"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRoot_Api(t *testing.T) {
	testcases := []struct {
		name string
		cmd  func(t *testing.T) *cli.Command
		test func(t *testing.T, cfg *static.Config, flags *cli.FlagSet)
	}{
		{
			name: "search index path",
			cmd: func(t *testing.T) *cli.Command {
				cmd := mokapi.NewCmdMokapi()
				cmd.SetArgs([]string{"--api-search-index-path", "/tmp"})
				return cmd
			},
			test: func(t *testing.T, cfg *static.Config, flags *cli.FlagSet) {
				require.Equal(t, "/tmp", cfg.Api.Search.IndexPath)
			},
		},
		{
			name: "search in memory",
			cmd: func(t *testing.T) *cli.Command {
				cmd := mokapi.NewCmdMokapi()
				cmd.SetArgs([]string{"--api-search-in-memory"})
				return cmd
			},
			test: func(t *testing.T, cfg *static.Config, flags *cli.FlagSet) {
				require.Equal(t, true, cfg.Api.Search.InMemory)
			},
		},
		{
			name: "search disabled",
			cmd: func(t *testing.T) *cli.Command {
				cmd := mokapi.NewCmdMokapi()
				cmd.SetArgs([]string{"--api-search-enabled", "false"})
				return cmd
			},
			test: func(t *testing.T, cfg *static.Config, flags *cli.FlagSet) {
				require.Equal(t, false, cfg.Api.Search.Enabled)
			},
		},
		{
			name: "playground off by default",
			cmd: func(t *testing.T) *cli.Command {
				cmd := mokapi.NewCmdMokapi()
				cmd.SetArgs([]string{})
				return cmd
			},
			test: func(t *testing.T, cfg *static.Config, flags *cli.FlagSet) {
				require.False(t, cfg.Api.Playground)
			},
		},
		{
			name: "playground cli",
			cmd: func(t *testing.T) *cli.Command {
				cmd := mokapi.NewCmdMokapi()
				cmd.SetArgs([]string{"--api-playground"})
				return cmd
			},
			test: func(t *testing.T, cfg *static.Config, flags *cli.FlagSet) {
				require.True(t, cfg.Api.Playground)
			},
		},
		{
			name: "playground env",
			cmd: func(t *testing.T) *cli.Command {
				t.Setenv("MOKAPI_API_PLAYGROUND", "true")
				cmd := mokapi.NewCmdMokapi()
				cmd.SetArgs([]string{})
				return cmd
			},
			test: func(t *testing.T, cfg *static.Config, flags *cli.FlagSet) {
				require.True(t, cfg.Api.Playground)
			},
		},
		{
			name: "playground file",
			cmd: func(t *testing.T) *cli.Command {
				f := filepath.Join(t.TempDir(), "mokapi.yaml")
				require.NoError(t, os.WriteFile(f, []byte("api:\n  playground: true\n"), 0644))
				cmd := mokapi.NewCmdMokapi()
				cmd.SetArgs([]string{"--config-file", f})
				return cmd
			},
			test: func(t *testing.T, cfg *static.Config, flags *cli.FlagSet) {
				require.True(t, cfg.Api.Playground)
			},
		},
		{
			name: "cors origins default",
			cmd: func(t *testing.T) *cli.Command {
				cmd := mokapi.NewCmdMokapi()
				cmd.SetArgs([]string{})
				return cmd
			},
			test: func(t *testing.T, cfg *static.Config, flags *cli.FlagSet) {
				require.Equal(t, []string{"*"}, cfg.Api.Cors.Origins)
			},
		},
		{
			name: "cors origins cli",
			cmd: func(t *testing.T) *cli.Command {
				cmd := mokapi.NewCmdMokapi()
				cmd.SetArgs([]string{"--api-cors-origins", "http://localhost:6006,https://storybook.example.com"})
				return cmd
			},
			test: func(t *testing.T, cfg *static.Config, flags *cli.FlagSet) {
				require.Equal(t, []string{"http://localhost:6006", "https://storybook.example.com"}, cfg.Api.Cors.Origins)
			},
		},
		{
			name: "cors origins env",
			cmd: func(t *testing.T) *cli.Command {
				t.Setenv("MOKAPI_API_CORS_ORIGINS", "http://localhost:6006,https://storybook.example.com")
				cmd := mokapi.NewCmdMokapi()
				cmd.SetArgs([]string{})
				return cmd
			},
			test: func(t *testing.T, cfg *static.Config, flags *cli.FlagSet) {
				require.Equal(t, []string{"http://localhost:6006", "https://storybook.example.com"}, cfg.Api.Cors.Origins)
			},
		},
		{
			name: "cors origins file",
			cmd: func(t *testing.T) *cli.Command {
				f := filepath.Join(t.TempDir(), "mokapi.yaml")
				data := "api:\n  cors:\n    origins:\n      - http://localhost:6006\n      - https://storybook.example.com\n"
				require.NoError(t, os.WriteFile(f, []byte(data), 0644))
				cmd := mokapi.NewCmdMokapi()
				cmd.SetArgs([]string{"--config-file", f})
				return cmd
			},
			test: func(t *testing.T, cfg *static.Config, flags *cli.FlagSet) {
				require.Equal(t, []string{"http://localhost:6006", "https://storybook.example.com"}, cfg.Api.Cors.Origins)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				cli.SetFileReader(&cli.FileReader{})
			}()

			cmd := tc.cmd(t)
			var cfg *static.Config
			cmd.Run = func(cmd *cli.Command, args []string) error {
				cfg = cmd.Config.(*static.Config)
				return nil
			}
			err := cmd.Execute()
			require.NoError(t, err)

			tc.test(t, cfg, cmd.Flags())
		})
	}
}
