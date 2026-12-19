package orm

import (
	"io/fs"
	"os"
	"testing"
)

// repoFS wraps the repo root so migration paths ("migrations/...") resolve.
type repoFS struct{ fs.FS }

func (r repoFS) ReadFile(name string) ([]byte, error)       { return fs.ReadFile(r.FS, name) }
func (r repoFS) ReadDir(name string) ([]fs.DirEntry, error) { return fs.ReadDir(r.FS, name) }

func repoFSForTest(t *testing.T) repoFS {
	t.Helper()
	return repoFS{os.DirFS("../..")}
}

type migrationsBefore struct {
	repoFS
	prefix string
}

func (f migrationsBefore) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := f.repoFS.ReadDir(name)
	var old []fs.DirEntry
	for _, e := range entries {
		if e.Name() < f.prefix {
			old = append(old, e)
		}
	}
	return old, err
}
