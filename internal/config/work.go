package config

import (
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/pflag"
)

type Work struct {
	Dir         string `json:"dir,omitempty"`
	SharedDir   string `json:"shared_dir,omitempty"`
	Host        string `json:"host,omitempty"`
	Port        int    `json:"port,omitempty"`
	Timeout     string `json:"timeout,omitempty"`
	InitTimeout string `json:"init_timeout,omitempty"`

	badPort string
}

const (
	DefaultWorkTimeout = 30 * time.Second
	DefaultInitTimeout = 2 * time.Minute
	DefaultWorkPort    = 31411
	DefaultWorkHost    = "127.0.0.1"
	DefaultWorkDir     = "utena/work"
	DefaultSharedDir   = "utena/work-server"
)

type workSetting struct {
	key   string
	env   string
	flag  string
	usage string
}

func workSettings() []workSetting {
	return []workSetting{
		{"work.dir", "UTENA_WORK_DIR", "work-dir", "absolute path of the directory holding the bd project (default ~/utena/work)"},
		{"work.shared_dir", "UTENA_WORK_SHARED_DIR", "work-shared-dir", "absolute path of bd's shared-server directory (default ~/utena/work-server)"},
		{"work.host", "UTENA_WORK_HOST", "work-host", "host where the separately run Dolt server listens"},
		{"work.port", "UTENA_WORK_PORT", "work-port", "port of the separately run Dolt server, 1 to 65535"},
		{"work.timeout", "UTENA_WORK_TIMEOUT", "work-timeout", "timeout of each bd call, a positive Go duration"},
		{"work.init_timeout", "UTENA_WORK_INIT_TIMEOUT", "work-init-timeout", "timeout of the first-use database creation, a positive Go duration"},
	}
}

func (w *Work) field(key string) *string {
	switch key {
	case "work.dir":
		return &w.Dir
	case "work.shared_dir":
		return &w.SharedDir
	case "work.host":
		return &w.Host
	case "work.timeout":
		return &w.Timeout
	case "work.init_timeout":
		return &w.InitTimeout
	}
	return nil
}

func (w *Work) set(key, value string) {
	if key == "work.port" {
		n, err := strconv.Atoi(value)
		if err != nil {
			w.badPort = value
			return
		}
		w.Port, w.badPort = n, ""
		return
	}
	*w.field(key) = value
}

func (w *Work) Defaults() {
	w.Host = DefaultWorkHost
	w.Port = DefaultWorkPort
	w.Timeout = DefaultWorkTimeout.String()
	w.InitTimeout = DefaultInitTimeout.String()
}

func (w *Work) RegisterFlags(fs *pflag.FlagSet) {
	for _, st := range workSettings() {
		fs.String(st.flag, "", st.usage)
	}
}

func (w *Work) ApplyFlags(fs *pflag.FlagSet) {
	for _, st := range workSettings() {
		if fs.Changed(st.flag) {
			v, _ := fs.GetString(st.flag)
			w.set(st.key, v)
		}
	}
}

func (w *Work) ApplyEnv(lookup func(string) (string, bool)) {
	for _, st := range workSettings() {
		if v, ok := lookup(st.env); ok {
			w.set(st.key, v)
		}
	}
}

func (w Work) NeedsHome() bool { return w.Dir == "" || w.SharedDir == "" }

func (w Work) Resolve(home string) Work {
	if w.Dir == "" {
		w.Dir = filepath.Join(home, DefaultWorkDir)
	}
	if w.SharedDir == "" {
		w.SharedDir = filepath.Join(home, DefaultSharedDir)
	}
	if w.Host == "" {
		w.Host = DefaultWorkHost
	}
	if w.Port == 0 {
		w.Port = DefaultWorkPort
	}
	return w
}

func (w Work) Address() string { return net.JoinHostPort(w.Host, strconv.Itoa(w.Port)) }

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
	if w.Host != "" && (strings.ContainsAny(w.Host, " \t\r\n/@") || strings.HasPrefix(w.Host, "-")) {
		return fmt.Errorf("work.host must be a host name or an address, got %q", w.Host)
	}
	if w.badPort != "" {
		return fmt.Errorf("work.port must be an integer from 1 to 65535, got %q", w.badPort)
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
