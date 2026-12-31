package acceptance

import (
	"bytes"
	"fmt"
	"mokapi/config/static"
	"mokapi/try"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/stretchr/testify/require"
)

// RefSharedFileSuite checks an API that keeps its schemas in a shared file without header: the file only holds
// names, `$ref: './schemas.yaml#/Pet'` points at one of them.
type RefSharedFileSuite struct {
	BaseSuite
	dir  string
	port int
}

func (suite *RefSharedFileSuite) SetupSuite() {
	suite.port = try.GetFreePort()
	suite.dir = writeFixtures(suite.T(), "ref-shared-file", map[string]int{"HTTP": suite.port})

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: suite.dir}}
	suite.initCmd(cfg)
}

// store sends the body to the API and returns the status code.
func (suite *RefSharedFileSuite) store(body string) int {
	res, err := http.Post(fmt.Sprintf("http://localhost:%d/pets/store", suite.port), "application/json", bytes.NewReader([]byte(body)))
	if err != nil {
		return 0
	}
	defer res.Body.Close()
	return res.StatusCode
}

func (suite *RefSharedFileSuite) TestSchemasInASharedFileValidateRequestsAndFollowAChange() {
	t := suite.T()
	named := func(name string) string { return fmt.Sprintf(`{"name": %v, "category": "dog"}`, name) }

	try.WaitFor(t, func() bool { return suite.store(named(`"Rex"`)) == http.StatusOK })
	require.Equal(t, http.StatusInternalServerError, suite.store(named("5")), "the name is a string")
	require.Equal(t, http.StatusInternalServerError, suite.store(`{"name": "Rex", "category": 7}`), "the category of the same file is a string")

	// the names are numbers now
	path := filepath.Join(suite.dir, "schemas.yaml")
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	changed := strings.Replace(string(raw), "type: string\n    category", "type: integer\n    category", 1)
	require.NotEqual(t, string(raw), changed)
	require.NoError(t, os.WriteFile(path, []byte(changed), 0o600))

	try.WaitFor(t, func() bool { return suite.store(named("5")) == http.StatusOK })
	require.Equal(t, http.StatusInternalServerError, suite.store(named(`"Rex"`)), "the name is a number")
}
