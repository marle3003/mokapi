package acceptance

import (
	"mokapi/schema/json/generator"
	"mokapi/schema/json/schema/schematest"
	"testing"

	"github.com/stretchr/testify/require"
)

// randomId draws one value from the process-global data generator.
func randomId(t *testing.T) any {
	t.Helper()
	v, err := generator.New(&generator.Request{
		Path:   []string{"id"},
		Schema: schematest.New("string"),
	})
	require.NoError(t, err)
	return v
}

// TestSeedGeneratorDoesNotPinTheDataOfLaterTests verifies that a test which fixes the generator
// seed for its exact-value assertions does not leave that seed behind. Otherwise the data of
// every later suite in TestAcceptance depends on which suites ran before and on how many values
// they drew.
func TestSeedGeneratorDoesNotPinTheDataOfLaterTests(t *testing.T) {
	generator.Seed(11)
	pinned := randomId(t)

	t.Run("test with a fixed seed", func(t *testing.T) {
		// draws nothing, so a leftover seed would show up as the pinned first value
		seedGenerator(t, 11)
	})

	// the first value of the next test
	require.NotEqual(t, pinned, randomId(t),
		"data of the next test is pinned to generator.Seed(11)")
}
