package runtime

import (
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"
)

// vanishingFS lists a file that is deleted before its size is read, as the index does it when it
// merges its segments.
type vanishingFS struct {
	fstest.MapFS
	name string
}

func (f vanishingFS) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := f.MapFS.ReadDir(name)
	for i, e := range entries {
		if e.Name() == f.name {
			entries[i] = vanishedEntry{e}
		}
	}
	return entries, err
}

type vanishedEntry struct{ fs.DirEntry }

func (vanishedEntry) Info() (fs.FileInfo, error) { return nil, fs.ErrNotExist }

func TestDirectorySize(t *testing.T) {
	files := fstest.MapFS{
		"a":       {Data: make([]byte, 10)},
		"store/b": {Data: make([]byte, 5)},
		"store/c": {Data: make([]byte, 7)},
	}

	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "sum of all files",
			test: func(t *testing.T) {
				size, err := directorySize(files)
				require.NoError(t, err)
				require.Equal(t, uint64(22), size)
			},
		},
		{
			name: "a file that is deleted meanwhile is skipped",
			test: func(t *testing.T) {
				size, err := directorySize(vanishingFS{MapFS: files, name: "b"})
				require.NoError(t, err)
				require.Equal(t, uint64(17), size)
			},
		},
		{
			name: "a missing directory has no size",
			test: func(t *testing.T) {
				_, err := directorySize(missingFS{})
				require.ErrorIs(t, err, fs.ErrNotExist)
			},
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) { tc.test(t) })
	}
}

type missingFS struct{}

func (missingFS) Open(string) (fs.File, error) { return nil, fs.ErrNotExist }
