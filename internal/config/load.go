package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
)

var (
	ErrUnexpectedArgument = errors.New("unexpected argument")
	ErrWrongType          = errors.New("wrong type")
	ErrTrailingData       = errors.New("trailing data after the config object")
)

const (
	configFlag = "config"
	configEnv  = "UTENA_CONFIG"
)

func Load(args []string, env func(string) (string, bool), readFile func(string) ([]byte, error)) (Config, error) {
	var cfg Config
	path, source, err := configPath(args, env)
	if err != nil {
		return Config{}, err
	}

	cfg.Defaults(env)
	if err := readConfigFile(&cfg, path, source, readFile); err != nil {
		return Config{}, err
	}
	if err := cfg.ApplyEnv(env); err != nil {
		return Config{}, err
	}
	if _, err := parseFlags(args, &cfg); err != nil {
		return Config{}, err
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func parseFlags(args []string, cfg *Config) (string, error) {
	var path string
	fset := flag.NewFlagSet("utena-server", flag.ContinueOnError)
	fset.SetOutput(io.Discard)
	fset.StringVar(&path, configFlag, "", "config file")
	cfg.RegisterFlags(fset)
	if err := fset.Parse(args); err != nil {
		return "", fmt.Errorf("parse flags: %w", err)
	}
	if fset.NArg() > 0 {
		return "", fmt.Errorf("%w: %q", ErrUnexpectedArgument, fset.Arg(0))
	}
	return path, nil
}

func configPath(args []string, env func(string) (string, bool)) (string, string, error) {
	var scratch Config
	path, err := parseFlags(args, &scratch)
	if err != nil {
		return "", "", err
	}
	if path != "" {
		return path, "--" + configFlag, nil
	}
	if p, ok := env(configEnv); ok && p != "" {
		return p, configEnv, nil
	}
	return filepath.Join(xdgDir(env, "XDG_CONFIG_HOME", ".config"), appName, "config.json"), "", nil
}

func readConfigFile(cfg *Config, path, source string, readFile func(string) ([]byte, error)) error {
	data, err := readFile(path)
	if err != nil {
		if source == "" && errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if source != "" {
			return fmt.Errorf("config file %s from %s: %w", path, source, err)
		}
		return fmt.Errorf("config file %s: %w", path, err)
	}

	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(cfg); err != nil {
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &typeErr) && typeErr.Field != "" {
			return fmt.Errorf("%s from %s: %w: want %s, got %s", typeErr.Field, path, ErrWrongType, typeErr.Type, typeErr.Value)
		}
		return fmt.Errorf("config file %s: %w", path, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("config file %s: %w", path, ErrTrailingData)
	}
	return nil
}
