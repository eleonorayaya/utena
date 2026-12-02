package config

import (
	"errors"
	"fmt"
	"path/filepath"
)

type Work struct {
	Dir       string `json:"dir,omitempty"`
	SharedDir string `json:"shared_dir,omitempty"`
	Port      int    `json:"port,omitempty"`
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
