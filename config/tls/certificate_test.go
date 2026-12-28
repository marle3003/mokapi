package tls_test

import (
	"github.com/stretchr/testify/require"
	"mokapi/config/tls"
	"os"
	"path"
	"strings"
	"testing"
)

func TestFileOrContent_Read(t *testing.T) {
	testcases := []struct {
		name        string
		content     tls.FileOrContent
		fileContent string
		test        func(t *testing.T, content tls.FileOrContent, fileContent string)
	}{
		{
			name:        "empty file",
			content:     "./foo.pem",
			fileContent: "",
			test: func(t *testing.T, content tls.FileOrContent, fileContent string) {
				temp := t.TempDir()
				err := os.WriteFile(path.Join(temp, "foo.pem"), []byte(fileContent), 0644)
				require.NoError(t, err)

				b, err := content.Read(temp)
				require.NoError(t, err)
				require.Equal(t, "", string(b))
			},
		},
		{
			name:        "file with content",
			content:     "./foo.pem",
			fileContent: "foo",
			test: func(t *testing.T, content tls.FileOrContent, fileContent string) {
				temp := t.TempDir()
				err := os.WriteFile(path.Join(temp, "foo.pem"), []byte(fileContent), 0644)
				require.NoError(t, err)

				b, err := content.Read(temp)
				require.NoError(t, err)
				require.Equal(t, "foo", string(b))
			},
		},
	}

	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			tc.test(t, tc.content, tc.fileContent)
		})
	}
}

func TestFileOrContent_ExistingPath(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(path.Join(dir, "foo.pem"), []byte("foo"), 0644))
	pem := "-----BEGIN PRIVATE KEY-----\n" + strings.Repeat("A", 300) + "\n-----END PRIVATE KEY-----\n"

	testcases := []struct {
		name       string
		content    tls.FileOrContent
		currentDir string
		path       string
		ok         bool
	}{
		{name: "absolute path", content: tls.FileOrContent(path.Join(dir, "foo.pem")), path: path.Join(dir, "foo.pem"), ok: true},
		{name: "relative to the directory", content: "./foo.pem", currentDir: dir, path: path.Join(dir, "foo.pem"), ok: true},
		{name: "relative without a directory", content: "./foo.pem", path: "./foo.pem", ok: false},
		{name: "path that does not exist", content: tls.FileOrContent(path.Join(dir, "missing.pem")), ok: false},
		{name: "content", content: "-----BEGIN PRIVATE KEY-----", ok: false},
		{name: "content longer than a file name", content: tls.FileOrContent(pem), ok: false},
		{name: "empty", content: "", ok: false},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			p, ok := tc.content.ExistingPath(tc.currentDir)
			require.Equal(t, tc.ok, ok)
			if tc.ok {
				require.Equal(t, tc.path, p)
			}
		})
	}
}
