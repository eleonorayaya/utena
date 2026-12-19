// Package atomicfile writes files so a reader never sees a partial one.
package atomicfile

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// Temp writes the bytes of r to a new temp file next to path, with mode perm, synced and closed,
// and returns its name. On error nothing is left behind.
func Temp(path string, r io.Reader, perm fs.FileMode) (string, error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*.tmp")
	if err != nil {
		return "", err
	}
	name := tmp.Name()
	err = fill(tmp, r, perm)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(name)
		return "", err
	}
	return name, nil
}

func fill(f *os.File, r io.Reader, perm fs.FileMode) error {
	if err := f.Chmod(perm); err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		return err
	}
	return f.Sync()
}

// Write replaces path with the bytes of r through Temp and a rename. verify, when not nil, runs
// after the bytes are written and before the rename; its error leaves path as it was.
func Write(path string, r io.Reader, perm fs.FileMode, verify func() error) error {
	name, err := Temp(path, r, perm)
	if err != nil {
		return err
	}
	if verify != nil {
		err = verify()
	}
	if err == nil {
		err = os.Rename(name, path)
	}
	if err != nil {
		_ = os.Remove(name)
	}
	return err
}
