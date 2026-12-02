package config

import (
	"fmt"
	"log/slog"
	"net"
	"time"

	"github.com/spf13/pflag"
)

type Server struct {
	Listen           string `json:"listen,omitempty"`
	DatabaseURL      string `json:"database_url,omitempty"`
	LogLevel         string `json:"log_level,omitempty"`
	DatabaseLogLevel string `json:"database_log_level,omitempty"`
	DatabaseTimeout  string `json:"database_timeout,omitempty"`
	ShutdownTimeout  string `json:"shutdown_timeout,omitempty"`
}

type setting struct {
	key   string
	env   string
	flag  string
	usage string
	value *string
}

func (s *Server) settings() []setting {
	return []setting{
		{"server.listen", "UTENA_LISTEN", "listen", "address to listen on", &s.Listen},
		{"server.database_url", "UTENA_DATABASE_URL", "database-url", "Postgres URL (prefer the file or environment: a flag shows in ps)", &s.DatabaseURL},
		{"server.log_level", "UTENA_LOG_LEVEL", "log-level", "log level: debug, info, warn or error", &s.LogLevel},
		{"server.database_log_level", "UTENA_DATABASE_LOG_LEVEL", "database-log-level", "database log level: debug, info, warn or error", &s.DatabaseLogLevel},
		{"server.database_timeout", "UTENA_DATABASE_TIMEOUT", "database-timeout", "database timeout, a positive Go duration", &s.DatabaseTimeout},
		{"server.shutdown_timeout", "UTENA_SHUTDOWN_TIMEOUT", "shutdown-timeout", "shutdown timeout, a positive Go duration", &s.ShutdownTimeout},
	}
}

func (s *Server) Defaults() {
	s.Listen = "127.0.0.1:8484"
	s.LogLevel = "info"
	s.DatabaseLogLevel = "warn"
	s.DatabaseTimeout = "5s"
	s.ShutdownTimeout = "10s"
}

func (s *Server) RegisterFlags(fs *pflag.FlagSet) {
	for _, st := range s.settings() {
		fs.String(st.flag, "", st.usage)
	}
}

func (s *Server) ApplyFlags(fs *pflag.FlagSet) {
	for _, st := range s.settings() {
		if fs.Changed(st.flag) {
			*st.value, _ = fs.GetString(st.flag)
		}
	}
}

func (s *Server) ApplyEnv(lookup func(string) (string, bool)) {
	for _, st := range s.settings() {
		if v, ok := lookup(st.env); ok {
			*st.value = v
		}
	}
}

type SettingError struct {
	Key     string
	Env     string
	Flag    string
	Problem string
}

func (e *SettingError) Error() string {
	if e.Flag == "" {
		return fmt.Sprintf("%s %s (file key %s, environment %s)", e.Key, e.Problem, e.Key, e.Env)
	}
	return fmt.Sprintf("%s %s (file key %s, environment %s, flag --%s)", e.Key, e.Problem, e.Key, e.Env, e.Flag)
}

func (s *Server) Validate() error {
	for _, st := range s.settings() {
		problem := ""
		switch st.key {
		case "server.listen":
			if _, _, err := net.SplitHostPort(*st.value); err != nil {
				problem = fmt.Sprintf("must be host:port, got %q", *st.value)
			}
		case "server.database_url":
			if *st.value == "" {
				problem = "is required"
			}
		case "server.log_level", "server.database_log_level":
			if _, err := ParseLevel(*st.value); err != nil {
				problem = fmt.Sprintf("must be debug, info, warn or error, got %q", *st.value)
			}
		default:
			if d, err := time.ParseDuration(*st.value); err != nil || d <= 0 {
				problem = fmt.Sprintf("must be a positive duration such as 5s, got %q", *st.value)
			}
		}
		if problem != "" {
			return &SettingError{Key: st.key, Env: st.env, Flag: st.flag, Problem: problem}
		}
	}
	return nil
}

func ParseLevel(v string) (slog.Level, error) {
	switch v {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	}
	return 0, fmt.Errorf("unknown level %q", v)
}

func (s *Server) LogLevelValue() slog.Level {
	l, _ := ParseLevel(s.LogLevel)
	return l
}

func (s *Server) DatabaseLogLevelValue() slog.Level {
	l, _ := ParseLevel(s.DatabaseLogLevel)
	return l
}

func (s *Server) DatabaseTimeoutValue() time.Duration {
	d, _ := time.ParseDuration(s.DatabaseTimeout)
	return d
}

func (s *Server) ShutdownTimeoutValue() time.Duration {
	d, _ := time.ParseDuration(s.ShutdownTimeout)
	return d
}
