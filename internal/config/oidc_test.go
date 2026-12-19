package config_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/config"
)

func serverWith(change func(s *config.Server)) config.Server {
	var s config.Server
	s.Defaults()
	s.DatabaseURL = "postgres://x"
	change(&s)
	return s
}

func TestServer_ValidateAuthSettings(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		change func(s *config.Server)
		key    string
	}{
		{"token mode with nothing new set", func(*config.Server) {}, ""},
		{"a bad mode", func(s *config.Server) { s.Auth = "saml" }, "server.auth"},
		{"oidc with no issuer", func(s *config.Server) { s.Auth = "oidc"; s.OIDCAudience = "https://r.example.test/api" }, "server.oidc_issuer"},
		{"oidc with an http issuer", func(s *config.Server) {
			s.Auth, s.OIDCIssuer, s.OIDCAudience = "oidc", "http://idp.example.test", "https://r.example.test/api"
		}, "server.oidc_issuer"},
		{"oidc with a trailing slash", func(s *config.Server) {
			s.Auth, s.OIDCIssuer, s.OIDCAudience = "oidc", "https://idp.example.test/", "https://r.example.test/api"
		}, "server.oidc_issuer"},
		{"oidc with a query", func(s *config.Server) {
			s.Auth, s.OIDCIssuer, s.OIDCAudience = "oidc", "https://idp.example.test?x=1", "https://r.example.test/api"
		}, "server.oidc_issuer"},
		{"oidc with no audience", func(s *config.Server) { s.Auth, s.OIDCIssuer = "oidc", "https://idp.example.test" }, "server.oidc_audience"},
		{"oidc with a bad timeout", func(s *config.Server) {
			s.Auth, s.OIDCIssuer, s.OIDCAudience, s.OIDCTimeout = "oidc", "https://idp.example.test", "a", "soon"
		}, "server.oidc_timeout"},
		{"oidc complete", func(s *config.Server) {
			s.Auth, s.OIDCIssuer, s.OIDCAudience, s.OIDCTimeout = "oidc", "https://idp.example.test/path", "a", "2s"
		}, ""},
		{"token mode with an issuer", func(s *config.Server) { s.OIDCIssuer = "https://idp.example.test" }, "server.oidc_issuer"},
		{"token mode with an audience", func(s *config.Server) { s.OIDCAudience = "a" }, "server.oidc_audience"},
		{"token mode with a timeout", func(s *config.Server) { s.OIDCTimeout = "9s" }, "server.oidc_timeout"},
		{"oidc with a client ID", func(s *config.Server) {
			s.Auth, s.OIDCIssuer, s.OIDCAudience, s.OIDCClientID = "oidc", "https://idp.example.test", "a", "custom"
		}, ""},
		{"oidc with an empty client ID", func(s *config.Server) {
			s.Auth, s.OIDCIssuer, s.OIDCAudience, s.OIDCClientID = "oidc", "https://idp.example.test", "a", ""
		}, "server.oidc_client_id"},
		{"token mode with an empty client ID", func(s *config.Server) { s.OIDCClientID = "" }, "server.oidc_client_id"},
		{"token mode with a client ID", func(s *config.Server) { s.OIDCClientID = "custom" }, "server.oidc_client_id"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := serverWith(tt.change)
			err := s.Validate()
			if tt.key == "" {
				assert.NoError(t, err)
				return
			}
			var se *config.SettingError
			require.ErrorAs(t, err, &se)
			assert.Equal(t, tt.key, se.Key)
		})
	}
}

func TestServer_OIDCClientIDDefaultsToUtenaAndComesFromTheEnvironment(t *testing.T) {
	t.Parallel()
	var s config.Server
	s.Defaults()
	assert.Equal(t, config.DefaultOIDCClientID, s.OIDCClientID)
	assert.Equal(t, "utena", s.OIDCClientID)

	s.ApplyEnv(func(name string) (string, bool) { return "custom", name == "UTENA_OIDC_CLIENT_ID" })

	assert.Equal(t, "custom", s.OIDCClientID)
}

func TestOrigin_ComparesSchemeHostAndPortWithDefaults(t *testing.T) {
	t.Parallel()
	tests := []struct {
		a, b string
		same bool
	}{
		{"https://r.example.test", "https://r.example.test:443/api", true},
		{"https://R.example.test/api", "https://r.example.test", true},
		{"http://127.0.0.1:8484", "http://127.0.0.1:8484/api", true},
		{"https://r.example.test", "http://r.example.test", false},
		{"https://r.example.test", "https://r.example.test:8443", false},
		{"https://r.example.test", "https://s.example.test", false},
	}
	for _, tt := range tests {
		a, err := config.Origin(tt.a)
		require.NoError(t, err)
		b, err := config.Origin(tt.b)
		require.NoError(t, err)
		assert.Equal(t, tt.same, a == b, "%s %s", tt.a, tt.b)
	}
}

func TestSessionPaths(t *testing.T) {
	t.Parallel()
	cache := func() (string, error) { return "/cache", nil }
	path, legacy := config.SessionPaths("/cfg/config.json", cache)
	assert.Equal(t, filepath.Join("/cache", "utena", "oidc.json"), path)
	assert.Equal(t, filepath.Join("/cfg", "oidc.json"), legacy)
	for _, none := range []func() (string, error){nil, func() (string, error) { return "", errors.New("no cache dir") }} {
		path, legacy = config.SessionPaths("/cfg/config.json", none)
		assert.Equal(t, filepath.Join("/cfg", "oidc.json"), path)
		assert.Empty(t, legacy)
	}
}
