package mokapi_test

import (
	"context"
	"fmt"
	"io"
	"mokapi/pkg/cmd/mokapi"
	"mokapi/try"
	"net/http"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

// The command wires the config watcher to the App, so the dashboard API shows a file that can't be parsed.
func TestMain_ServesFileThatFailedToLoad(t *testing.T) {
	output := logrus.StandardLogger().Out
	logrus.SetOutput(io.Discard)
	defer logrus.SetOutput(output)
	spec := createTempFile(t, "broken.yaml", "openapi: 3.0\npaths: [")
	port := try.GetFreePort()

	cmd := mokapi.NewCmdMokapi()
	// no health server: it would use the default port 8080. No search: the test stops Mokapi before
	// the search index is ready.
	cmd.SetArgs([]string{
		"--providers-file-filename", spec,
		"--api-port", fmt.Sprint(port),
		"--no-health-enabled",
		"--no-api-search-enabled",
	})
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan error)
	go func() { stopped <- cmd.ExecuteWithContext(ctx) }()
	defer func() {
		cancel()
		require.NoError(t, <-stopped)
	}()

	try.WaitFor(t, func() bool {
		res, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/configs", port))
		if err != nil {
			return false
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		return strings.Contains(string(body), `broken.yaml","provider":"file"`) && strings.Contains(string(body), `"error":{`)
	})
}
