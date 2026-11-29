package config

import (
	"errors"
	"path/filepath"
)

var ErrNotAbsolute = errors.New("must be an absolute path")

type Config struct {
	DataDir string `toml:"data_dir" env:"UTENA_DATA_DIR" flag:"data-dir"`
}

func (c Config) Validate() error {
	if !filepath.IsAbs(c.DataDir) {
		return &FieldError{Key: "data_dir", Err: ErrNotAbsolute}
	}
	return nil
}

func Load(args []string, env func(string) (string, bool), readFile func(string) ([]byte, error)) (Config, error) {
	cfg := Config{DataDir: filepath.Join(xdgDir(env, "XDG_DATA_HOME", ".local/share"), "utena")}
	if err := LoadInto(&cfg, args, env, readFile); err != nil {
		return Config{}, err
	}
	return cfg, nil
}
