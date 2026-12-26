package directory_test

import (
	"mokapi/providers/directory"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIsPasswordAttribute(t *testing.T) {
	for _, name := range []string{"userPassword", "userpassword", "USERPASSWORD", "userPassword;x-foo", "userPassword;binary;x-foo"} {
		require.True(t, directory.IsPasswordAttribute(name), name)
	}
	for _, name := range []string{"cn", "userPasswordHint", "x-userPassword", "password", ""} {
		require.False(t, directory.IsPasswordAttribute(name), name)
	}
}
