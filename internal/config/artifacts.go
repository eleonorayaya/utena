package config

import (
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/spf13/pflag"
)

const (
	ArtifactsDir = "dir"
	ArtifactsS3  = "s3"

	DefaultArtifactsDir     = "utena/artifacts"
	DefaultArtifactsRegion  = "us-east-1"
	DefaultArtifactsMaxSize = "104857600"
	DefaultArtifactsTimeout = "5m"

	EnvArtifactsAccessKeyID     = "UTENA_ARTIFACTS_S3_ACCESS_KEY_ID"
	EnvArtifactsSecretAccessKey = "UTENA_ARTIFACTS_S3_SECRET_ACCESS_KEY"
)

var artifactsPrefixPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9/-]*/$`)

type Artifacts struct {
	Store       string `json:"store,omitempty"`
	Dir         string `json:"dir,omitempty"`
	S3Endpoint  string `json:"s3_endpoint,omitempty"`
	S3Bucket    string `json:"s3_bucket,omitempty"`
	S3Region    string `json:"s3_region,omitempty"`
	S3Prefix    string `json:"s3_prefix,omitempty"`
	S3PathStyle string `json:"s3_path_style,omitempty"`
	MaxSize     string `json:"max_size,omitempty"`
	Timeout     string `json:"timeout,omitempty"`

	AccessKeyID     string `json:"-"`
	SecretAccessKey string `json:"-"`
}

func (a *Artifacts) settings() []setting {
	return []setting{
		{"artifacts.store", "UTENA_ARTIFACTS_STORE", "artifacts-store", "where artifacts are stored: dir or s3", &a.Store},
		{"artifacts.dir", "UTENA_ARTIFACTS_DIR", "artifacts-dir", "absolute path of the directory of the dir store (default ~/utena/artifacts)", &a.Dir},
		{"artifacts.s3_endpoint", "UTENA_ARTIFACTS_S3_ENDPOINT", "", "", &a.S3Endpoint},
		{"artifacts.s3_bucket", "UTENA_ARTIFACTS_S3_BUCKET", "", "", &a.S3Bucket},
		{"artifacts.s3_region", "UTENA_ARTIFACTS_S3_REGION", "", "", &a.S3Region},
		{"artifacts.s3_prefix", "UTENA_ARTIFACTS_S3_PREFIX", "", "", &a.S3Prefix},
		{"artifacts.s3_path_style", "UTENA_ARTIFACTS_S3_PATH_STYLE", "", "", &a.S3PathStyle},
		{"artifacts.max_size", "UTENA_ARTIFACTS_MAX_SIZE", "artifacts-max-size", "largest artifact in bytes, an integer of at least 1", &a.MaxSize},
		{"artifacts.timeout", "UTENA_ARTIFACTS_TIMEOUT", "artifacts-timeout", "timeout of each call to the artifact store, a positive Go duration", &a.Timeout},
	}
}

func (a *Artifacts) Defaults() {
	a.Store = ArtifactsDir
	a.S3Region = DefaultArtifactsRegion
	a.S3PathStyle = "true"
	a.MaxSize = DefaultArtifactsMaxSize
	a.Timeout = DefaultArtifactsTimeout
}

func (a *Artifacts) RegisterFlags(fs *pflag.FlagSet) {
	for _, st := range a.settings() {
		if st.flag != "" {
			fs.String(st.flag, "", st.usage)
		}
	}
}

func (a *Artifacts) ApplyFlags(fs *pflag.FlagSet) {
	for _, st := range a.settings() {
		if st.flag != "" && fs.Changed(st.flag) {
			*st.value, _ = fs.GetString(st.flag)
		}
	}
}

func (a *Artifacts) ApplyEnv(lookup func(string) (string, bool)) {
	for _, st := range a.settings() {
		if v, ok := lookup(st.env); ok {
			*st.value = v
		}
	}
	a.AccessKeyID, _ = lookup(EnvArtifactsAccessKeyID)
	a.SecretAccessKey, _ = lookup(EnvArtifactsSecretAccessKey)
}

func (a *Artifacts) Validate() error {
	s3 := a.Store == ArtifactsS3
	for _, st := range a.settings() {
		problem := ""
		v := *st.value
		switch st.key {
		case "artifacts.store":
			if v != ArtifactsDir && v != ArtifactsS3 {
				problem = fmt.Sprintf("must be dir or s3, got %q", v)
			}
		case "artifacts.dir":
			if v != "" && !filepath.IsAbs(v) {
				problem = fmt.Sprintf("must be an absolute path, got %q", v)
			}
		case "artifacts.s3_endpoint":
			switch {
			case !s3 && v != "":
				problem = "is set but artifacts.store is dir"
			case s3:
				problem = endpointProblem(v)
			}
		case "artifacts.s3_bucket":
			switch {
			case !s3 && v != "":
				problem = "is set but artifacts.store is dir"
			case s3 && v == "":
				problem = "is required when artifacts.store is s3"
			}
		case "artifacts.s3_region":
			switch {
			case !s3 && v != DefaultArtifactsRegion:
				problem = "is set but artifacts.store is dir"
			case v == "":
				problem = "must not be empty"
			}
		case "artifacts.s3_prefix":
			switch {
			case !s3 && v != "":
				problem = "is set but artifacts.store is dir"
			case v != "" && !artifactsPrefixPattern.MatchString(v):
				problem = fmt.Sprintf("must match %s, got %q", artifactsPrefixPattern, v)
			}
		case "artifacts.s3_path_style":
			switch {
			case v != "true" && v != "false":
				problem = fmt.Sprintf("must be true or false, got %q", v)
			case !s3 && v != "true":
				problem = "is set but artifacts.store is dir"
			}
		case "artifacts.max_size":
			if n, err := strconv.ParseInt(v, 10, 64); err != nil || n < 1 {
				problem = fmt.Sprintf("must be an integer of at least 1, got %q", v)
			}
		case "artifacts.timeout":
			if d, err := time.ParseDuration(v); err != nil || d <= 0 {
				problem = fmt.Sprintf("must be a positive duration such as 5m, got %q", v)
			}
		}
		if problem != "" {
			return &SettingError{Key: st.key, Env: st.env, Flag: st.flag, Problem: problem}
		}
	}
	for _, env := range []struct{ name, value string }{{EnvArtifactsAccessKeyID, a.AccessKeyID}, {EnvArtifactsSecretAccessKey, a.SecretAccessKey}} {
		switch {
		case s3 && env.value == "":
			return fmt.Errorf("environment %s is required when artifacts.store is s3", env.name)
		case !s3 && env.value != "":
			return fmt.Errorf("environment %s is set but artifacts.store is dir; unset it", env.name)
		}
	}
	return nil
}

func endpointProblem(v string) string {
	if v == "" {
		return "is required when artifacts.store is s3"
	}
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return fmt.Sprintf("must be an http or https URL with no path, query or fragment, got %q", v)
	}
	return ""
}

func (a Artifacts) NeedsHome() bool { return a.Store == ArtifactsDir && a.Dir == "" }

func (a Artifacts) Resolve(home string) Artifacts {
	if a.Store == ArtifactsDir && a.Dir == "" {
		a.Dir = filepath.Join(home, DefaultArtifactsDir)
	}
	return a
}

func (a Artifacts) MaxSizeValue() int64 {
	n, _ := strconv.ParseInt(a.MaxSize, 10, 64)
	return n
}

func (a Artifacts) TimeoutValue() time.Duration {
	d, _ := time.ParseDuration(a.Timeout)
	return d
}

func (a Artifacts) PathStyleValue() bool { return a.S3PathStyle == "true" }
