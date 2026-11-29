package config

import (
	"errors"
	"fmt"
	"path/filepath"
	"time"
)

var ErrNotAbsolute = errors.New("must be an absolute path")

type Config struct {
	DataDir string `json:"data_dir" env:"UTENA_DATA_DIR" flag:"data-dir"`
}

func (c Config) Validate() error {
	if !filepath.IsAbs(c.DataDir) {
		return &FieldError{Key: "data_dir", Err: ErrNotAbsolute}
	}
	return nil
}

type Duration time.Duration

func (d Duration) MarshalText() ([]byte, error) {
	return []byte(time.Duration(d).String()), nil
}

func (d *Duration) UnmarshalText(text []byte) error {
	v, err := time.ParseDuration(string(text))
	if err != nil {
		return fmt.Errorf("parse duration: %w", err)
	}
	*d = Duration(v)
	return nil
}

func Load(args []string, env func(string) (string, bool), readFile func(string) ([]byte, error)) (Config, error) {
	cfg := Config{DataDir: filepath.Join(xdgDir(env, "XDG_DATA_HOME", ".local/share"), "utena")}
	if err := LoadInto(&cfg, args, env, readFile); err != nil {
		return Config{}, err
	}
	return cfg, nil
}
