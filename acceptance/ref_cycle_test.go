package acceptance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mokapi/config/static"
	"mokapi/try"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/stretchr/testify/require"
)

// RefCycleSuite checks a specification that is split into files that refer to each other: Pet.yaml has an
// owner, Owner.yaml has a list of pets, and refers to the name of the pet in the specification. An unrelated
// API runs next to it.
type RefCycleSuite struct {
	BaseSuite
	dir  string
	port int
}

func (suite *RefCycleSuite) SetupSuite() {
	suite.port = try.GetFreePort()
	suite.dir = writeFixtures(suite.T(), "ref-cycle", map[string]int{"HTTP": suite.port})

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: suite.dir}}
	suite.initCmd(cfg)
}

// nestedPet returns a pet whose owner has pets that have an owner again, levels deep. The level 1 is the pet,
// 2 its owner, 3 a pet of the owner and so on. name returns the name of the object at a level.
func nestedPet(levels int, name func(level int) any) map[string]any {
	var inner map[string]any
	for level := levels; level >= 1; level-- {
		obj := map[string]any{"name": name(level)}
		if inner != nil {
			if level%2 == 1 {
				obj["owner"] = inner
			} else {
				obj["pets"] = []any{inner}
			}
		}
		inner = obj
	}
	return inner
}

// store sends the pet to the API and returns the status code.
func (suite *RefCycleSuite) store(pet map[string]any) int {
	body, err := json.Marshal(pet)
	suite.Require().NoError(err)
	res, err := http.Post(fmt.Sprintf("http://localhost:%d/pets/store", suite.port), "application/json", bytes.NewReader(body))
	if err != nil {
		return 0
	}
	defer res.Body.Close()
	return res.StatusCode
}

func (suite *RefCycleSuite) waitForStatus(expected int, pet map[string]any) {
	suite.T().Helper()
	try.WaitFor(suite.T(), func() bool { return suite.store(pet) == expected })
}

func (suite *RefCycleSuite) TestFilesThatReferenceEachOtherWorkAndFollowAChange() {
	t := suite.T()
	const levels = 6
	allStrings := func(int) any { return "x" }
	wrongAtLevel5 := func(level int) any {
		if level == 5 {
			return 5
		}
		return "x"
	}
	ownersWithNumbers := func(level int) any {
		if level%2 == 0 {
			return 5
		}
		return "x"
	}

	// the unrelated API doesn't wait for the files that refer to each other
	try.GetRequest(t, fmt.Sprintf("http://localhost:%d/other/ping", suite.port), nil, try.HasBody("pong"))

	// the pet is checked against the owner and the pets of the owner, as deep as it goes
	suite.waitForStatus(http.StatusOK, nestedPet(levels, allStrings))
	require.Equal(t, http.StatusInternalServerError, suite.store(nestedPet(levels, wrongAtLevel5)), "the wrong name at level 5")

	// Owner.yaml is changed: the names of owners are numbers now, also the ones that Pet.yaml leads to
	owner, err := os.ReadFile(filepath.Join(suite.dir, "Owner.yaml"))
	require.NoError(t, err)
	changed := strings.Replace(string(owner), "type: string", "type: integer", 1)
	require.NoError(t, os.WriteFile(filepath.Join(suite.dir, "Owner.yaml"), []byte(changed), 0o600))

	suite.waitForStatus(http.StatusOK, nestedPet(levels, ownersWithNumbers))
	require.Equal(t, http.StatusInternalServerError, suite.store(nestedPet(levels, allStrings)), "the names of owners are strings")
	try.GetRequest(t, fmt.Sprintf("http://localhost:%d/other/ping", suite.port), nil, try.HasBody("pong"))
}
