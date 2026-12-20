package acceptance

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// fixedPort matches a host with a port in a fixture: a well-known local host name or the value of
// a server's url/host key. Fixtures must use a __NAME__ placeholder (see writeFixtures) so that
// parallel acceptance runs don't answer each other's requests; :0 lets the OS choose.
var fixedPort = regexp.MustCompile(`(?:(?:localhost|127\.0\.0\.1|0\.0\.0\.0|[\w-]+\.local)|\b(?:url|host):\s*['"]?[\w.*-]+):(\d+)`)

func TestFixturesUseNoFixedPorts(t *testing.T) {
	var found []string
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(path, ".go") || filepath.Dir(path) == "." {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(content), "\n") {
			for _, m := range fixedPort.FindAllStringSubmatch(line, -1) {
				if m[1] != "0" {
					found = append(found, path+":"+strconv.Itoa(i+1)+": "+strings.TrimSpace(line))
				}
			}
		}
		return nil
	})
	require.NoError(t, err)
	require.Empty(t, found, "fixtures must use a __NAME__ placeholder instead of a fixed port")
}
