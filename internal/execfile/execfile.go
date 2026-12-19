package execfile

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

func Write(path string, data []byte) error {
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	shared, err := sharedCopy(data)
	if err != nil {
		return os.WriteFile(path, data, 0o700)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Link(shared, path); err != nil {
		return os.WriteFile(path, data, 0o700)
	}
	return nil
}

func sharedCopy(data []byte) (string, error) {
	dir := filepath.Join(os.TempDir(), "utena-execfile-"+strconv.Itoa(os.Getuid()))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	shared := filepath.Join(dir, hex.EncodeToString(sum[:]))
	if info, err := os.Stat(shared); err == nil && info.Size() == int64(len(data)) {
		return shared, nil
	}
	tmp, err := os.CreateTemp(dir, ".tmp-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if err := tmp.Chmod(0o700); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tmp.Name(), shared); err != nil {
		return "", err
	}
	return shared, nil
}
