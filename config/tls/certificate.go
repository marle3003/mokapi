package tls

import (
	"os"
	"strings"
)

type FileOrContent string

func (f FileOrContent) Read(currentDir string) ([]byte, error) {
	if path, ok := f.ExistingPath(currentDir); ok {
		return os.ReadFile(path)
	}
	return []byte(f.String()), nil
}

// ExistingPath returns the file the value names, the way Read opens it: a path starting with ./ is relative to
// currentDir. It is false if no file is there, then Read takes the value as the content. A content that is
// longer than a file name can't be a path either.
func (f FileOrContent) ExistingPath(currentDir string) (string, bool) {
	path := f.String()
	if strings.HasPrefix(path, "./") && currentDir != "" {
		path = strings.Replace(path, ".", currentDir, 1)
	}

	_, err := os.Stat(path)
	return path, err == nil
}

func (f FileOrContent) String() string {
	return string(f)
}
