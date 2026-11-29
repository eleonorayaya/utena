package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

var (
	ErrUnexpectedArgument = errors.New("unexpected argument")
	ErrUnknownKey         = errors.New("unknown key")
	ErrWrongType          = errors.New("wrong type")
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
	tables   map[string]bool
	sources  map[string]string
}

func LoadInto(dst any, args []string, env func(string) (string, bool), readFile func(string) ([]byte, error)) error {
	root := reflect.ValueOf(dst).Elem()
	l := &loader{tables: map[string]bool{}, sources: map[string]string{}}
	if err := l.collect(root, ""); err != nil {
		return err
	}

	flags, configPath, err := l.parseFlags(args)
	if err != nil {
		return err
	}

	if err := l.applyFile(env, readFile, configPath); err != nil {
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

func (l *loader) collect(v reflect.Value, prefix string) error {
	t := v.Type()
	for i := range t.NumField() {
		f := t.Field(i)
		name, ok := f.Tag.Lookup("toml")
		if !ok {
			continue
		}
		key := prefix + name
		fv := v.Field(i)
		if fv.Kind() == reflect.Struct && fv.Type() != reflect.TypeFor[time.Duration]() {
			l.tables[key] = true
			if err := l.collect(fv, key+"."); err != nil {
				return err
			}
			continue
		}
		if !supported(fv.Type()) {
			return fmt.Errorf("%s: %w: %s", key, ErrUnsupportedType, fv.Type())
		}
		l.settings = append(l.settings, setting{key: key, env: f.Tag.Get("env"), flag: f.Tag.Get("flag"), value: fv})
		l.sources[key] = sourceDflt
	}
	return nil
}

func supported(t reflect.Type) bool {
	if t == reflect.TypeFor[time.Duration]() {
		return true
	}
	switch t.Kind() {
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

func (l *loader) applyFile(env func(string) (string, bool), readFile func(string) ([]byte, error), flagPath string) error {
	path, source := flagPath, "--"+configFlag
	if path == "" {
		if p, ok := env(configEnv); ok && p != "" {
			path, source = p, configEnv
		}
	}
	explicit := path != ""
	if !explicit {
		path = filepath.Join(xdgDir(env, "XDG_CONFIG_HOME", ".config"), "utena", "utenad.toml")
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

	var raw map[string]any
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return fmt.Errorf("config file %s: %w", path, err)
	}

	tables := slices.Sorted(maps.Keys(l.tables))
	for _, key := range tables {
		v, ok := lookup(raw, key)
		if !ok {
			continue
		}
		if _, isTable := v.(map[string]any); !isTable {
			return fmt.Errorf("%s from %s: %w: want a table", key, path, ErrWrongType)
		}
	}

	used := map[string]bool{}
	for _, s := range l.settings {
		v, ok := lookup(raw, s.key)
		if !ok {
			continue
		}
		used[s.key] = true
		if err := setTOML(s.value, v); err != nil {
			return fmt.Errorf("%s from %s: %w", s.key, path, err)
		}
		l.sources[s.key] = path
	}

	var unknown []string
	walkKeys(raw, "", func(key string) {
		if !used[key] && !l.tables[key] {
			unknown = append(unknown, key)
		}
	})
	if len(unknown) > 0 {
		slices.Sort(unknown)
		return fmt.Errorf("config file %s: %w: %s", path, ErrUnknownKey, strings.Join(unknown, ", "))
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
		f := t.Field(i)
		name, ok := f.Tag.Lookup("toml")
		fv := v.Field(i)
		if !ok || fv.Kind() != reflect.Struct || fv.Type() == reflect.TypeFor[time.Duration]() {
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

func lookup(raw map[string]any, key string) (any, bool) {
	parts := strings.Split(key, ".")
	cur := raw
	for _, p := range parts[:len(parts)-1] {
		next, ok := cur[p].(map[string]any)
		if !ok {
			return nil, false
		}
		cur = next
	}
	v, ok := cur[parts[len(parts)-1]]
	return v, ok
}

func walkKeys(raw map[string]any, prefix string, fn func(string)) {
	for k, v := range raw {
		if sub, ok := v.(map[string]any); ok && len(sub) > 0 {
			walkKeys(sub, prefix+k+".", fn)
			continue
		}
		fn(prefix + k)
	}
}

func setTOML(dst reflect.Value, v any) error {
	if dst.Type() == reflect.TypeFor[time.Duration]() {
		s, ok := v.(string)
		if !ok {
			return fmt.Errorf("%w: want a duration string", ErrWrongType)
		}
		return setString(dst, s)
	}
	switch dst.Kind() {
	case reflect.String:
		s, ok := v.(string)
		if !ok {
			return fmt.Errorf("%w: want a string", ErrWrongType)
		}
		dst.SetString(s)
	case reflect.Int:
		n, ok := v.(int64)
		if !ok {
			return fmt.Errorf("%w: want an integer", ErrWrongType)
		}
		dst.SetInt(n)
	case reflect.Bool:
		b, ok := v.(bool)
		if !ok {
			return fmt.Errorf("%w: want a boolean", ErrWrongType)
		}
		dst.SetBool(b)
	default:
		return fmt.Errorf("%w: %s", ErrUnsupportedType, dst.Type())
	}
	return nil
}

func setString(dst reflect.Value, s string) error {
	if dst.Type() == reflect.TypeFor[time.Duration]() {
		d, err := time.ParseDuration(s)
		if err != nil {
			return fmt.Errorf("parse duration: %w", err)
		}
		dst.SetInt(int64(d))
		return nil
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
