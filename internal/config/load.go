package config

import (
	"bytes"
	"encoding"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
)

var (
	ErrUnexpectedArgument = errors.New("unexpected argument")
	ErrWrongType          = errors.New("wrong type")
	ErrTrailingData       = errors.New("trailing data after the config object")
	ErrUnsupportedType    = errors.New("unsupported type")
	ErrDuplicateFlag      = errors.New("flag defined twice")
)

const (
	configFlag = "config"
	configEnv  = "UTENA_CONFIG"
	sourceDflt = "default"
)

type FieldError struct {
	Key string
	Err error
}

func (e *FieldError) Error() string {
	return e.Key + ": " + e.Err.Error()
}

func (e *FieldError) Unwrap() error {
	return e.Err
}

type validator interface {
	Validate() error
}

type setting struct {
	key   string
	env   string
	flag  string
	value reflect.Value
}

type loader struct {
	settings []setting
	sources  map[string]string
}

func LoadInto(dst any, args []string, env func(string) (string, bool), readFile func(string) ([]byte, error)) error {
	root := reflect.ValueOf(dst).Elem()
	l := &loader{sources: map[string]string{}}
	if err := l.collect(root, ""); err != nil {
		return err
	}

	flags, configPath, err := l.parseFlags(args)
	if err != nil {
		return err
	}

	if err := l.applyFile(dst, env, readFile, configPath); err != nil {
		return err
	}
	if err := l.applyEnv(env); err != nil {
		return err
	}
	if err := l.applyFlags(flags); err != nil {
		return err
	}
	return l.validate(root, "")
}

func jsonName(f reflect.StructField) (string, bool) {
	tag, ok := f.Tag.Lookup("json")
	if !ok {
		return "", false
	}
	name, _, _ := strings.Cut(tag, ",")
	return name, name != "" && name != "-"
}

func (l *loader) collect(v reflect.Value, prefix string) error {
	t := v.Type()
	for i := range t.NumField() {
		f := t.Field(i)
		name, ok := jsonName(f)
		if !ok {
			continue
		}
		key := prefix + name
		fv := v.Field(i)
		if fv.Kind() == reflect.Struct {
			if err := l.collect(fv, key+"."); err != nil {
				return err
			}
			continue
		}
		if !supported(fv) {
			return fmt.Errorf("%s: %w: %s", key, ErrUnsupportedType, fv.Type())
		}
		l.settings = append(l.settings, setting{key: key, env: f.Tag.Get("env"), flag: f.Tag.Get("flag"), value: fv})
		l.sources[key] = sourceDflt
	}
	return nil
}

func supported(v reflect.Value) bool {
	if _, ok := v.Addr().Interface().(encoding.TextUnmarshaler); ok {
		return true
	}
	switch v.Kind() {
	case reflect.String, reflect.Int, reflect.Bool:
		return true
	default:
		return false
	}
}

func (l *loader) parseFlags(args []string) (map[string]string, string, error) {
	fset := flag.NewFlagSet("utenad", flag.ContinueOnError)
	fset.SetOutput(io.Discard)
	set := map[string]string{}
	record := func(name string) func(string) error {
		return func(s string) error {
			set[name] = s
			return nil
		}
	}
	fset.Func(configFlag, "config file", record(configFlag))
	for _, s := range l.settings {
		if s.flag == "" {
			continue
		}
		if fset.Lookup(s.flag) != nil {
			return nil, "", fmt.Errorf("%s: %w: --%s", s.key, ErrDuplicateFlag, s.flag)
		}
		if s.value.Kind() == reflect.Bool {
			fset.BoolFunc(s.flag, s.key, record(s.flag))
		} else {
			fset.Func(s.flag, s.key, record(s.flag))
		}
	}
	if err := fset.Parse(args); err != nil {
		return nil, "", fmt.Errorf("parse flags: %w", err)
	}
	if fset.NArg() > 0 {
		return nil, "", fmt.Errorf("%w: %q", ErrUnexpectedArgument, fset.Arg(0))
	}
	return set, set[configFlag], nil
}

func (l *loader) applyFile(dst any, env func(string) (string, bool), readFile func(string) ([]byte, error), flagPath string) error {
	path, source := flagPath, "--"+configFlag
	if path == "" {
		if p, ok := env(configEnv); ok && p != "" {
			path, source = p, configEnv
		}
	}
	explicit := path != ""
	if !explicit {
		path = filepath.Join(xdgDir(env, "XDG_CONFIG_HOME", ".config"), "utena", "utenad.json")
	}

	data, err := readFile(path)
	if err != nil {
		if !explicit && errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if explicit {
			return fmt.Errorf("config file %s from %s: %w", path, source, err)
		}
		return fmt.Errorf("config file %s: %w", path, err)
	}

	before := make([]any, len(l.settings))
	for i, s := range l.settings {
		before[i] = s.value.Interface()
	}

	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &typeErr) && typeErr.Field != "" {
			return fmt.Errorf("%s from %s: %w: want %s, got %s", typeErr.Field, path, ErrWrongType, typeErr.Type, typeErr.Value)
		}
		return fmt.Errorf("config file %s: %w", path, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("config file %s: %w", path, ErrTrailingData)
	}

	for i, s := range l.settings {
		if !s.value.Equal(reflect.ValueOf(before[i])) {
			l.sources[s.key] = path
		}
	}
	return nil
}

func (l *loader) applyEnv(env func(string) (string, bool)) error {
	for _, s := range l.settings {
		if s.env == "" {
			continue
		}
		v, ok := env(s.env)
		if !ok {
			continue
		}
		if err := setString(s.value, v); err != nil {
			return fmt.Errorf("%s from %s: %w", s.key, s.env, err)
		}
		l.sources[s.key] = s.env
	}
	return nil
}

func (l *loader) applyFlags(flags map[string]string) error {
	for _, s := range l.settings {
		if s.flag == "" {
			continue
		}
		v, ok := flags[s.flag]
		if !ok {
			continue
		}
		source := "--" + s.flag
		if err := setString(s.value, v); err != nil {
			return fmt.Errorf("%s from %s: %w", s.key, source, err)
		}
		l.sources[s.key] = source
	}
	return nil
}

func (l *loader) validate(v reflect.Value, prefix string) error {
	t := v.Type()
	for i := range t.NumField() {
		name, ok := jsonName(t.Field(i))
		fv := v.Field(i)
		if !ok || fv.Kind() != reflect.Struct {
			continue
		}
		if err := l.validate(fv, prefix+name+"."); err != nil {
			return err
		}
	}

	val, ok := v.Addr().Interface().(validator)
	if !ok {
		return nil
	}
	err := val.Validate()
	if err == nil {
		return nil
	}
	var fe *FieldError
	if errors.As(err, &fe) {
		key := prefix + fe.Key
		return fmt.Errorf("%s from %s: %w", key, l.sources[key], fe.Err)
	}
	if prefix == "" {
		return err
	}
	return fmt.Errorf("%s: %w", strings.TrimSuffix(prefix, "."), err)
}

func setString(dst reflect.Value, s string) error {
	if u, ok := dst.Addr().Interface().(encoding.TextUnmarshaler); ok {
		return u.UnmarshalText([]byte(s))
	}
	switch dst.Kind() {
	case reflect.String:
		dst.SetString(s)
	case reflect.Int:
		n, err := strconv.Atoi(s)
		if err != nil {
			return fmt.Errorf("parse integer: %w", err)
		}
		dst.SetInt(int64(n))
	case reflect.Bool:
		b, err := strconv.ParseBool(s)
		if err != nil {
			return fmt.Errorf("parse boolean: %w", err)
		}
		dst.SetBool(b)
	default:
		return fmt.Errorf("%w: %s", ErrUnsupportedType, dst.Type())
	}
	return nil
}

func xdgDir(env func(string) (string, bool), name, fallback string) string {
	if v, ok := env(name); ok && v != "" {
		return v
	}
	home, _ := env("HOME")
	return filepath.Join(home, fallback)
}
