package config

import (
	"fmt"
	"log/slog"
	"net"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/pflag"
)

const (
	AuthToken          = "token"
	AuthOIDC           = "oidc"
	DefaultOIDCTimeout = "5s"
)

const (
	PermissionsLog     = "log"
	PermissionsEnforce = "enforce"
)

const MinDatabaseConnections = 2

const MinIdentityKeyLength = 32

const (
	AgentTokensLog     = "log"
	AgentTokensEnforce = "enforce"
)

type Server struct {
	Auth                   string `json:"auth,omitempty"`
	OIDCIssuer             string `json:"oidc_issuer,omitempty"`
	OIDCAudience           string `json:"oidc_audience,omitempty"`
	OIDCClientID           string `json:"oidc_client_id,omitempty"`
	OIDCTimeout            string `json:"oidc_timeout,omitempty"`
	Listen                 string `json:"listen,omitempty"`
	DatabaseURL            string `json:"database_url,omitempty"`
	SQLite                 string `json:"sqlite,omitempty"`
	LogLevel               string `json:"log_level,omitempty"`
	DatabaseLogLevel       string `json:"database_log_level,omitempty"`
	DatabaseTimeout        string `json:"database_timeout,omitempty"`
	DatabaseMaxConnections string `json:"database_max_connections,omitempty"`
	ShutdownTimeout        string `json:"shutdown_timeout,omitempty"`
	Permissions            string `json:"permissions,omitempty"`
	AgentTokens            string `json:"agent_tokens,omitempty"`
	IdentityKey            string `json:"identity_key,omitempty"`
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
		{"server.auth", "UTENA_AUTH", "auth", "how requests are authenticated: token or oidc", &s.Auth},
		{"server.oidc_issuer", "UTENA_OIDC_ISSUER", "", "", &s.OIDCIssuer},
		{"server.oidc_audience", "UTENA_OIDC_AUDIENCE", "", "", &s.OIDCAudience},
		{"server.oidc_client_id", "UTENA_OIDC_CLIENT_ID", "", "", &s.OIDCClientID},
		{"server.oidc_timeout", "UTENA_OIDC_TIMEOUT", "oidc-timeout", "timeout of each call to the OIDC provider, a positive Go duration", &s.OIDCTimeout},
		{"server.listen", "UTENA_LISTEN", "listen", "address to listen on", &s.Listen},
		{"server.database_url", "UTENA_DATABASE_URL", "", "", &s.DatabaseURL},
		{"server.sqlite", "UTENA_SQLITE", "sqlite", "absolute path of the SQLite database file, instead of server.database_url", &s.SQLite},
		{"server.log_level", "UTENA_LOG_LEVEL", "log-level", "log level: debug, info, warn or error", &s.LogLevel},
		{"server.database_log_level", "UTENA_DATABASE_LOG_LEVEL", "database-log-level", "database log level: debug, info, warn or error", &s.DatabaseLogLevel},
		{"server.database_timeout", "UTENA_DATABASE_TIMEOUT", "database-timeout", "database timeout, a positive Go duration", &s.DatabaseTimeout},
		{"server.database_max_connections", "UTENA_DATABASE_MAX_CONNECTIONS", "database-max-connections", "most open database connections, an integer of at least 2", &s.DatabaseMaxConnections},
		{"server.shutdown_timeout", "UTENA_SHUTDOWN_TIMEOUT", "shutdown-timeout", "shutdown timeout, a positive Go duration", &s.ShutdownTimeout},
		{"server.permissions", "UTENA_PERMISSIONS", "permissions", "what a missing grant does: log (only log it) or enforce (refuse it)", &s.Permissions},
		{"server.agent_tokens", "UTENA_AGENT_TOKENS", "agent-tokens", "what a missing or wrong agent token does: log (only log it) or enforce (refuse it)", &s.AgentTokens},
		{"server.identity_key", "UTENA_IDENTITY_KEY", "identity-key", "key that signs agent tokens, at least 32 characters; required when server.agent_tokens is enforce", &s.IdentityKey},
	}
}

func (s *Server) Defaults() {
	s.Auth = AuthToken
	s.OIDCClientID = DefaultOIDCClientID
	s.OIDCTimeout = DefaultOIDCTimeout
	s.Listen = "127.0.0.1:8484"
	s.LogLevel = "info"
	s.DatabaseLogLevel = "warn"
	s.DatabaseTimeout = "5s"
	s.DatabaseMaxConnections = "4"
	s.ShutdownTimeout = "10s"
	s.Permissions = PermissionsEnforce
	s.AgentTokens = AgentTokensLog
}

func registerFlags(fs *pflag.FlagSet, settings []setting) {
	for _, st := range settings {
		if st.flag != "" {
			fs.String(st.flag, "", st.usage)
		}
	}
}

func applyFlags(fs *pflag.FlagSet, settings []setting) {
	for _, st := range settings {
		if st.flag != "" && fs.Changed(st.flag) {
			*st.value, _ = fs.GetString(st.flag)
		}
	}
}

func applyEnv(lookup func(string) (string, bool), settings []setting) {
	for _, st := range settings {
		if v, ok := lookup(st.env); ok {
			*st.value = v
		}
	}
}

func (s *Server) RegisterFlags(fs *pflag.FlagSet) { registerFlags(fs, s.settings()) }

func (s *Server) ApplyFlags(fs *pflag.FlagSet) { applyFlags(fs, s.settings()) }

func (s *Server) ApplyEnv(lookup func(string) (string, bool)) { applyEnv(lookup, s.settings()) }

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
		case "server.auth":
			if *st.value != AuthToken && *st.value != AuthOIDC {
				problem = fmt.Sprintf("must be token or oidc, got %q", *st.value)
			}
		case "server.oidc_issuer":
			switch s.Auth {
			case AuthOIDC:
				if err := ValidateIssuer(*st.value); err != nil {
					problem = err.Error()
				}
			case AuthToken:
				if *st.value != "" {
					problem = "is set but server.auth is token"
				}
			}
		case "server.oidc_audience":
			switch s.Auth {
			case AuthOIDC:
				if *st.value == "" {
					problem = "is required when server.auth is oidc"
				}
			case AuthToken:
				if *st.value != "" {
					problem = "is set but server.auth is token"
				}
			}
		case "server.oidc_client_id":
			if *st.value == "" {
				problem = "must not be empty"
			} else if s.Auth == AuthToken && *st.value != DefaultOIDCClientID {
				problem = "is set but server.auth is token"
			}
		case "server.oidc_timeout":
			if d, err := time.ParseDuration(*st.value); err != nil || d <= 0 {
				problem = fmt.Sprintf("must be a positive duration such as 5s, got %q", *st.value)
			} else if s.Auth == AuthToken && *st.value != DefaultOIDCTimeout {
				problem = "is set but server.auth is token"
			}
		case "server.listen":
			if _, _, err := net.SplitHostPort(*st.value); err != nil {
				problem = fmt.Sprintf("must be host:port, got %q", *st.value)
			}
		case "server.database_url":
			if *st.value == "" && s.SQLite == "" {
				problem = "is required"
			}
		case "server.sqlite":
			switch {
			case *st.value == "":
			case s.DatabaseURL != "":
				problem = "and server.database_url are both set; set only one"
			case strings.Contains(*st.value, ":memory:"):
				problem = "must name a file on disk, not :memory:"
			case !path.IsAbs(*st.value):
				problem = fmt.Sprintf("must be an absolute path, got %q", *st.value)
			case strings.HasSuffix(*st.value, "/"):
				problem = "must name a file, not a directory"
			}
		case "server.database_max_connections":
			if n, err := strconv.Atoi(*st.value); err != nil || n < MinDatabaseConnections {
				problem = fmt.Sprintf("must be an integer of at least %d, got %q", MinDatabaseConnections, *st.value)
			}
		case "server.permissions":
			if *st.value != PermissionsLog && *st.value != PermissionsEnforce {
				problem = fmt.Sprintf("must be log or enforce, got %q", *st.value)
			}
		case "server.agent_tokens":
			if *st.value != AgentTokensLog && *st.value != AgentTokensEnforce {
				problem = fmt.Sprintf("must be log or enforce, got %q", *st.value)
			}
		case "server.identity_key":
			switch {
			case *st.value == "" && s.AgentTokens == AgentTokensEnforce:
				problem = "is required when server.agent_tokens is enforce"
			case *st.value != "" && len(*st.value) < MinIdentityKeyLength:
				problem = fmt.Sprintf("must be at least %d characters", MinIdentityKeyLength)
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

func (s *Server) OIDCTimeoutValue() time.Duration {
	d, _ := time.ParseDuration(s.OIDCTimeout)
	return d
}

func (s *Server) DatabaseMaxConnectionsValue() int {
	n, _ := strconv.Atoi(s.DatabaseMaxConnections)
	return n
}

func (s *Server) ShutdownTimeoutValue() time.Duration {
	d, _ := time.ParseDuration(s.ShutdownTimeout)
	return d
}
