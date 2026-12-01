package config

import (
	"errors"
	"flag"
	"fmt"
	"path/filepath"
	"time"
)

const appName = "utena-next"

var ErrNotAbsolute = errors.New("must be an absolute path")

type Config struct {
	Host Host `json:"host"`
}

func (c *Config) Defaults(env func(string) (string, bool)) {
	c.Host.Defaults(env)
}

func (c *Config) RegisterFlags(fs *flag.FlagSet) {
	c.Host.RegisterFlags(fs)
}

func (c *Config) ApplyEnv(env func(string) (string, bool)) error {
	return c.Host.ApplyEnv(env)
}

func (c *Config) Validate() error {
	return c.Host.Validate()
}

type Host struct {
	Root string `json:"root"`
}

func (h *Host) Defaults(env func(string) (string, bool)) {
	home, _ := env("HOME")
	h.Root = filepath.Join(home, appName+"-sessions")
}

func (h *Host) RegisterFlags(fs *flag.FlagSet) {
	fs.StringVar(&h.Root, "host-root", h.Root, "directory a host keeps its sessions in")
}

func (h *Host) ApplyEnv(env func(string) (string, bool)) error {
	if v, ok := env("UTENA_HOST_ROOT"); ok {
		h.Root = v
	}
	return nil
}

func (h *Host) Validate() error {
	if !filepath.IsAbs(h.Root) {
		return fmt.Errorf("host.root: %w", ErrNotAbsolute)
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
