package config

import (
	"errors"
	"flag"
	"fmt"
	"path/filepath"
	"time"
)

var ErrNotAbsolute = errors.New("must be an absolute path")

type Config struct {
	DataDir string `json:"data_dir"`
}

func (c *Config) Defaults(env func(string) (string, bool)) {
	c.DataDir = filepath.Join(xdgDir(env, "XDG_DATA_HOME", ".local/share"), "utena")
}

func (c *Config) RegisterFlags(fs *flag.FlagSet) {
	fs.StringVar(&c.DataDir, "data-dir", c.DataDir, "directory for the daemon's database and files")
}

func (c *Config) ApplyEnv(env func(string) (string, bool)) error {
	if v, ok := env("UTENA_DATA_DIR"); ok {
		c.DataDir = v
	}
	return nil
}

func (c *Config) Validate() error {
	if !filepath.IsAbs(c.DataDir) {
		return fmt.Errorf("data_dir: %w", ErrNotAbsolute)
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

func xdgDir(env func(string) (string, bool), name, fallback string) string {
	if v, ok := env(name); ok && v != "" {
		return v
	}
	home, _ := env("HOME")
	return filepath.Join(home, fallback)
}
