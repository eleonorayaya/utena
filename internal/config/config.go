package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/eleonorayaya/utena/internal/atomicfile"
)

const EnvConfig = "UTENA_CONFIG"

type Config struct {
	Client    Client    `json:"client,omitzero"`
	Server    Server    `json:"server,omitzero"`
	Work      Work      `json:"work,omitzero"`
	Artifacts Artifacts `json:"artifacts,omitzero"`
}

func Path(lookup func(string) (string, bool), userConfigDir func() (string, error)) (string, error) {
	if p, ok := lookup(EnvConfig); ok && p != "" {
		return p, nil
	}
	dir, err := userConfigDir()
	if err != nil {
		return "", fmt.Errorf("find config directory: %w", err)
	}
	return filepath.Join(dir, "utena", "config.json"), nil
}

func Load(path string, into *Config) (bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return true, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return true, errors.New("unexpected data after the JSON object")
	}
	return true, nil
}

func Save(path string, c Config) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(path, append(data, '\n'))
}

func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return atomicfile.Write(path, bytes.NewReader(data), 0o600, nil)
}
