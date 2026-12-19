package config

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/eleonorayaya/utena/internal/atomicfile"
)

const workTokenBytes = 32

func WorkTokenPath(workDir string) string {
	return filepath.Join(workDir, ".beads", "serve-token")
}

func EnsureWorkToken(workDir string) error {
	path := WorkTokenPath(workDir)
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	raw := make([]byte, workTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return fmt.Errorf("make the work token: %w", err)
	}
	return createFile(path, []byte(hex.EncodeToString(raw)+"\n"))
}

func ReadWorkToken(workDir string) (string, error) {
	path := WorkTokenPath(workDir)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("the work token file %s does not exist", path)
	}
	if err != nil {
		return "", fmt.Errorf("read the work token file: %w", err)
	}
	token, err := ParseToken(string(data))
	if err != nil {
		return "", fmt.Errorf("the work token file %s %s", path, err)
	}
	if len(token) < MinTokenLength {
		return "", fmt.Errorf("the work token file %s is shorter than %d characters", path, MinTokenLength)
	}
	return token, nil
}

func createFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	name, err := atomicfile.Temp(path, bytes.NewReader(data), 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(name) }()
	err = os.Link(name, path)
	if err == nil || errors.Is(err, fs.ErrExist) {
		return nil
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}
