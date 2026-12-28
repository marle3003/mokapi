package mokapi_test

import (
	"encoding/json"
	"mokapi/config/static"
	"mokapi/pkg/cli"
	"mokapi/pkg/cmd/mokapi"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// eventStoreSnippet is an entry of the file that the dashboard builds its help from. Part of the snippets
// are left out for a name that the form can't take, with the reason that the help shows.
type eventStoreSnippet struct {
	Name     string            `json:"name"`
	Size     int64             `json:"size"`
	Snippets map[string]string `json:"snippets"`
	LeftOut  map[string]string `json:"leftOut"`
}

// The dashboard shows how to change the size of an event store for the config file, the command line and the
// environment. Each snippet is started as a user would copy it, and has to give the size of the entry.
// webui/src/test-support/event-store-snippets.json is read by the dashboard tests too, so the two can't drift apart.
func TestEventStoreSnippets(t *testing.T) {
	data, err := os.ReadFile("../../../webui/src/test-support/event-store-snippets.json")
	require.NoError(t, err)
	var entries []eventStoreSnippet
	require.NoError(t, json.Unmarshal(data, &entries))
	require.NotEmpty(t, entries)

	for _, entry := range entries {
		for _, form := range []string{"file", "cli", "env"} {
			snippet, ok := entry.Snippets[form]
			if !ok {
				require.NotEmpty(t, entry.LeftOut[form], "%s: the form %s has neither a snippet nor a reason", entry.Name, form)
				continue
			}
			require.NotContains(t, entry.LeftOut, form, "%s: the form %s has a snippet and a reason", entry.Name, form)

			t.Run(entry.Name+"/"+form, func(t *testing.T) {
				cmd := mokapi.NewCmdMokapi()
				cmd.Run = func(cmd *cli.Command, args []string) error { return nil }
				args := []string{}

				switch form {
				case "file":
					args = append(args, "--config-file", createTempFile(t, "mokapi.yaml", snippet+"\n"))
				case "cli":
					args = append(args, shellWords(t, snippet)...)
				case "env":
					for _, word := range shellWords(t, snippet) {
						name, value, found := strings.Cut(word, "=")
						require.True(t, found, word)
						t.Setenv(name, value)
					}
				}

				cmd.SetArgs(args)
				require.NoError(t, cmd.Execute())

				store := cmd.Config.(*static.Config).Event.Store
				require.Contains(t, store, entry.Name)
				require.Equal(t, entry.Size, store[entry.Name].Size)
			})
		}
	}
}

// shellWords splits a line the way a POSIX shell does for text in single quotes and escaped characters.
func shellWords(t *testing.T, line string) []string {
	t.Helper()
	var words []string
	var word strings.Builder
	inWord, quoted := false, false
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case quoted && c == '\'':
			quoted = false
		case quoted:
			word.WriteByte(c)
		case c == '\'':
			quoted, inWord = true, true
		case c == '\\' && i+1 < len(line):
			i++
			word.WriteByte(line[i])
			inWord = true
		case c == ' ':
			if inWord {
				words = append(words, word.String())
				word.Reset()
				inWord = false
			}
		default:
			word.WriteByte(c)
			inWord = true
		}
	}
	require.False(t, quoted, "unterminated quote in %s", line)
	if inWord {
		words = append(words, word.String())
	}
	return words
}
