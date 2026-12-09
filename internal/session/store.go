package session

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/eleonorayaya/utena/internal/atomicfile"
)

const lockPoll = 20 * time.Millisecond

var (
	ErrExpired = errors.New("session expired or rejected; run utena login")
	ErrLocked  = errors.New("session file is locked by another utena process")
)

// ErrReadOnly is wrapped by the error of a refresh that cannot save the new tokens.
var ErrReadOnly = errors.New("session directory is not writable")

type Session struct {
	Issuer        string    `json:"issuer"`
	Audience      string    `json:"audience"`
	ClientID      string    `json:"client_id"`
	AccessToken   string    `json:"access_token"`
	AccessExpires time.Time `json:"access_expires"`
	RefreshToken  string    `json:"refresh_token"`
}

type FileError struct {
	Path string
	Err  error
}

func (e *FileError) Error() string {
	return fmt.Sprintf("session file %s: %v: run utena login", e.Path, e.Err)
}

func (e *FileError) Unwrap() error { return e.Err }

type Store struct {
	path     string
	legacy   string
	lockPath string
}

// NewStore returns the store of the session file at path; its lock is path plus ".lock", in the same
// directory. That directory must be one stable path for every utena process and writable from an
// agent sandbox (utena under the user cache directory). legacy is where older versions kept the
// file ("" for none): it is read when path does not exist, and moved to path when that works.
func NewStore(path, legacy string) *Store {
	return &Store{path: path, legacy: legacy, lockPath: path + ".lock"}
}

func (s *Store) LockPath() string { return s.lockPath }

// CheckWritable fails with ErrReadOnly unless a temp file can be created next to the session file,
// which is what Write needs. A refresh calls it before spending a refresh token it could not save.
func (s *Store) CheckWritable() error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("%w: %v", ErrReadOnly, err)
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(s.path)+"-probe-*.tmp")
	if err != nil {
		return fmt.Errorf("%w: %v", ErrReadOnly, err)
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return nil
}

func (s *Store) Path() string { return s.path }

// Read returns the session. When only the legacy file exists it is read and moved to the new path if
// that can be done without waiting (a read-only legacy directory keeps the old copy, which the next
// write supersedes).
func (s *Store) Read() (Session, bool, error) {
	sess, exists, err := readFile(s.path)
	if exists || s.legacy == "" {
		return sess, exists, err
	}
	sess, exists, err = readFile(s.legacy)
	if exists && err == nil {
		s.migrate(sess)
	}
	return sess, exists, err
}

func (s *Store) migrate(sess Session) {
	unlock, err := s.Lock(0)
	if err != nil {
		return
	}
	defer unlock()
	if _, err := os.Stat(s.path); err == nil {
		return
	}
	_ = s.Write(sess)
}

func readFile(path string) (Session, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Session{}, false, nil
	}
	if err != nil {
		return Session{}, true, &FileError{Path: path, Err: err}
	}
	var sess Session
	if err := json.Unmarshal(data, &sess); err != nil {
		return Session{}, true, &FileError{Path: path, Err: err}
	}
	if sess.Issuer == "" || sess.Audience == "" || sess.ClientID == "" || sess.AccessToken == "" || sess.RefreshToken == "" || sess.AccessExpires.IsZero() {
		return Session{}, true, &FileError{Path: path, Err: errors.New("a field is missing")}
	}
	return sess, true, nil
}

func (s *Store) Write(sess Session) error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(sess, "", "  ")
	if err != nil {
		return err
	}
	if err := atomicfile.Write(s.path, bytes.NewReader(append(data, '\n')), 0o600, nil); err != nil {
		return err
	}
	if s.legacy != "" {
		_ = os.Remove(s.legacy)
	}
	return nil
}

func (s *Store) Remove() error {
	for _, path := range []string{s.path, s.legacy} {
		if path == "" {
			continue
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (s *Store) Lock(wait time.Duration) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(s.lockPath), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(s.lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(wait)
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() {
				_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
				_ = f.Close()
			}, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			_ = f.Close()
			return nil, err
		}
		if time.Now().After(deadline) {
			_ = f.Close()
			return nil, ErrLocked
		}
		time.Sleep(lockPoll)
	}
}
