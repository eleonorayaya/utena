package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

const (
	EnvToken       = "UTENA_TOKEN"
	TokenFileName  = "token"
	MinTokenLength = 32
)

var ErrNoToken = errors.New("no token is set")

type TokenError struct {
	Source  string
	Problem string
}

func (e *TokenError) Error() string { return fmt.Sprintf("token from %s %s", e.Source, e.Problem) }

func TokenPath(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), TokenFileName)
}

func ParseToken(raw string) (string, error) {
	token := strings.TrimRight(raw, "\r\n")
	if token == "" {
		return "", errors.New("is empty")
	}
	if strings.IndexFunc(token, unicode.IsSpace) >= 0 {
		return "", errors.New("has whitespace inside it")
	}
	return token, nil
}

func LoadToken(lookup func(string) (string, bool), configPath string) (string, error) {
	if v, ok := lookup(EnvToken); ok {
		token, err := ParseToken(v)
		if err != nil {
			return "", &TokenError{Source: "environment " + EnvToken, Problem: err.Error()}
		}
		return token, nil
	}
	if configPath == "" {
		return "", ErrNoToken
	}
	path := TokenPath(configPath)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", ErrNoToken
	}
	if err != nil {
		return "", &TokenError{Source: "file " + path, Problem: err.Error()}
	}
	token, err := ParseToken(string(data))
	if err != nil {
		return "", &TokenError{Source: "file " + path, Problem: err.Error()}
	}
	return token, nil
}

func SaveToken(configPath, token string) error {
	return writeFile(TokenPath(configPath), []byte(token+"\n"), ".token-*.tmp")
}
