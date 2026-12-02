package config

import (
	"errors"
	"fmt"
	"path/filepath"
	"time"
)

type Work struct {
	Dir         string `json:"dir,omitempty"`
	SharedDir   string `json:"shared_dir,omitempty"`
	Port        int    `json:"port,omitempty"`
	Timeout     string `json:"timeout,omitempty"`
	InitTimeout string `json:"init_timeout,omitempty"`
}

const (
	DefaultWorkTimeout = 30 * time.Second
	DefaultInitTimeout = 2 * time.Minute
	DefaultWorkPort    = 31411
	DefaultWorkDir     = "utena/work"
	DefaultSharedDir   = "utena/work-server"
)

func (w Work) NeedsHome() bool { return w.Dir == "" || w.SharedDir == "" }

func (w Work) Resolve(home string) Work {
	if w.Dir == "" {
		w.Dir = filepath.Join(home, DefaultWorkDir)
	}
	if w.SharedDir == "" {
		w.SharedDir = filepath.Join(home, DefaultSharedDir)
	}
	if w.Port == 0 {
		w.Port = DefaultWorkPort
	}
	return w
}

func (w Work) InitTimeoutValue() time.Duration {
	if w.InitTimeout == "" {
		return DefaultInitTimeout
	}
	d, _ := time.ParseDuration(w.InitTimeout)
	return d
}

func (w Work) TimeoutValue() time.Duration {
	if w.Timeout == "" {
		return DefaultWorkTimeout
	}
	d, _ := time.ParseDuration(w.Timeout)
	return d
}

func (w Work) Validate() error {
	if w.Dir != "" && !filepath.IsAbs(w.Dir) {
		return fmt.Errorf("work.dir must be an absolute path, got %q", w.Dir)
	}
	if w.SharedDir != "" && !filepath.IsAbs(w.SharedDir) {
		return fmt.Errorf("work.shared_dir must be an absolute path, got %q", w.SharedDir)
	}
	if w.Port < 0 || w.Port > 65535 {
		return fmt.Errorf("work.port must be an integer from 1 to 65535, got %d", w.Port)
	}
	if w.Timeout != "" {
		if d, err := time.ParseDuration(w.Timeout); err != nil || d <= 0 {
			return fmt.Errorf("work.timeout must be a positive duration such as 30s, got %q", w.Timeout)
		}
	}
	if w.InitTimeout != "" {
		if d, err := time.ParseDuration(w.InitTimeout); err != nil || d <= 0 {
			return fmt.Errorf("work.init_timeout must be a positive duration such as 2m, got %q", w.InitTimeout)
		}
	}
	return nil
}

func (w Work) Missing() []string {
	var keys []string
	if w.Dir == "" {
		keys = append(keys, "work.dir")
	}
	if w.SharedDir == "" {
		keys = append(keys, "work.shared_dir")
	}
	if w.Port == 0 {
		keys = append(keys, "work.port")
	}
	return keys
}

func ValidatePort(port int) error {
	if port < 1 || port > 65535 {
		return errors.New("the port must be an integer from 1 to 65535")
	}
	return nil
}
