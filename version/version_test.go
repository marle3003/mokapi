package version

import (
	"encoding/json"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
	"testing"
)

func TestVersion(t *testing.T) {
	testcases := []struct {
		name string
		s    string
		test func(t *testing.T, v Version)
	}{
		{
			name: "empty",
			s:    "",
			test: func(t *testing.T, v Version) {
				require.Equal(t, "0.0.0", v.String())
				require.True(t, v.IsEmpty())
			},
		},
		{
			name: "major",
			s:    "1",
			test: func(t *testing.T, v Version) {
				require.Equal(t, "1.0.0", v.String())
				require.Equal(t, 1, v.Major)
				require.False(t, v.IsEmpty())
			},
		},
		{
			name: "major error",
			s:    "a",
			test: func(t *testing.T, v Version) {
				require.Equal(t, "0.0.0", v.String())
			},
		},
		{
			name: "minor",
			s:    "1.1",
			test: func(t *testing.T, v Version) {
				require.Equal(t, "1.1.0", v.String())
				require.Equal(t, 1, v.Minor)
			},
		},
		{
			name: "minor error",
			s:    "1.b",
			test: func(t *testing.T, v Version) {
				require.Equal(t, "1.0.0", v.String())
			},
		},
		{
			name: "patch",
			s:    "1.1.1",
			test: func(t *testing.T, v Version) {
				require.Equal(t, "1.1.1", v.String())
				require.Equal(t, 1, v.Patch)
			},
		},
		{
			name: "patch error",
			s:    "1.1.c",
			test: func(t *testing.T, v Version) {
				require.Equal(t, "1.1.0", v.String())
			},
		},
		{
			name: "IsEqual",
			s:    "1.1.0",
			test: func(t *testing.T, v Version) {
				require.True(t, v.IsEqual(New("1.1.0")))
				require.False(t, v.IsEqual(New("1.1.1")))
			},
		},
		{
			name: "IsLower",
			s:    "1.1.0",
			test: func(t *testing.T, v Version) {
				require.True(t, v.IsLower(New("1.1.1")))
				require.False(t, v.IsLower(New("1.1.0")))
			},
		},
		{
			name: "IsLower compares major before minor before patch",
			s:    "2.0.0",
			test: func(t *testing.T, v Version) {
				v150, v119, v120, v110, v111 := New("1.5.0"), New("1.1.9"), New("1.2.0"), New("1.1.0"), New("1.1.1")
				require.False(t, v.IsLower(v150))
				require.True(t, v150.IsLower(v))
				require.False(t, v120.IsLower(v119))
				require.True(t, v119.IsLower(v120))
				require.True(t, v110.IsLower(v111))
			},
		},
		{
			name: "IsLower equal versions are not lower",
			s:    "2.0.0",
			test: func(t *testing.T, v Version) {
				require.False(t, v.IsLower(New("2.0.0")))
			},
		},
		{
			name: "IsSupported",
			s:    "1.1.0",
			test: func(t *testing.T, v Version) {
				require.True(t, v.IsSupported(New("1.1.0")))
				require.True(t, v.IsSupported(New("1.1.1")))
				require.False(t, v.IsSupported(New("1.2.0")))
				require.False(t, v.IsSupported(New("2.1.0")))
				require.False(t, v.IsSupported())
			},
		},
		{
			name: "IsSupported patch version of a minor version entry",
			s:    "1.1.9",
			test: func(t *testing.T, v Version) {
				require.True(t, v.IsSupported(New("1.0"), New("1.1")))
			},
		},
		{
			name: "short form",
			s:    "3.1",
			test: func(t *testing.T, v Version) {
				require.Equal(t, "3.1.0", v.String())
			},
		},
		{
			name: "pre-release suffix",
			s:    "3.1.0-rc0",
			test: func(t *testing.T, v Version) {
				require.Equal(t, "3.1.0", v.String())
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			v := New(tc.s)
			tc.test(t, v)
		})
	}
}

func TestVersion_UnmarshalJSON(t *testing.T) {
	var v Version
	err := json.Unmarshal([]byte(`"1.2.3"`), &v)
	require.NoError(t, err)
	require.Equal(t, "1.2.3", v.String())

	err = json.Unmarshal([]byte(`{}`), &v)
	require.Error(t, err)
}

func TestVersion_UnmarshalYAML(t *testing.T) {
	var v Version
	err := yaml.Unmarshal([]byte(`1.2.3`), &v)
	require.NoError(t, err)
	require.Equal(t, "1.2.3", v.String())

	err = yaml.Unmarshal([]byte(`{}`), &v)
	require.Error(t, err)
}
