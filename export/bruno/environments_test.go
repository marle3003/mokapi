package bruno

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEnvironmentNames(t *testing.T) {
	testcases := []struct {
		name      string
		preferred []string
		urls      []string
		expected  []string
	}{
		{
			name:      "preferred name is slugged",
			preferred: []string{"Local Development"},
			urls:      []string{"ws://localhost:8000"},
			expected:  []string{"local-development"},
		},
		{
			name:      "single url without scheme",
			preferred: []string{""},
			urls:      []string{"http://foo.api/foo"},
			expected:  []string{"foo.api-foo"},
		},
		{
			name:      "ws scheme is removed",
			preferred: []string{""},
			urls:      []string{"ws://localhost:8000"},
			expected:  []string{"localhost-8000"},
		},
		{
			name:      "wss scheme is removed",
			preferred: []string{""},
			urls:      []string{"wss://chat.example.com"},
			expected:  []string{"chat.example.com"},
		},
		{
			name:      "common prefix is removed",
			preferred: []string{"", ""},
			urls:      []string{"ws://localhost:8000/a", "ws://localhost:8000/b"},
			expected:  []string{"a", "b"},
		},
		{
			name:      "different schemes are kept",
			preferred: []string{"", ""},
			urls:      []string{"ws://foo.bar", "http://bar.foo"},
			expected:  []string{"ws-foo.bar", "http-bar.foo"},
		},
		{
			name:      "same preferred names are numbered",
			preferred: []string{"Local", "local"},
			urls:      []string{"ws://a", "ws://b"},
			expected:  []string{"local", "local-2"},
		},
		{
			name:      "name without letters falls back to env",
			preferred: []string{"", ""},
			urls:      []string{"ws://---", "ws://:::"},
			expected:  []string{"env", "env-2"},
		},
		{
			name:      "name is limited",
			preferred: []string{strings.Repeat("a", 50)},
			urls:      []string{"ws://a"},
			expected:  []string{strings.Repeat("a", 45)},
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.expected, EnvironmentNames(tc.preferred, tc.urls))
		})
	}
}

func TestCollection_SetServers(t *testing.T) {
	t.Run("no server", func(t *testing.T) {
		var c Collection
		c.SetServers(nil)
		require.Nil(t, c.Config)
		require.Nil(t, c.Request)
	})

	t.Run("first server is the default", func(t *testing.T) {
		var c Collection
		c.SetServers([]Server{
			{PreferredName: "Local", Description: "local server", BaseUrl: "ws://localhost:8000"},
			{BaseUrl: "wss://chat.example.com"},
		})

		require.Equal(t, []Variable{{Name: "baseUrl", Value: "ws://localhost:8000"}}, c.Request.Variables)
		require.Equal(t, []Environment{
			{Name: "local", Description: "local server", Variables: []Variable{{Name: "baseUrl", Value: "ws://localhost:8000"}}},
			{Name: "s-chat.example.com", Variables: []Variable{{Name: "baseUrl", Value: "wss://chat.example.com"}}},
		}, c.Config.Environments)
	})
}
