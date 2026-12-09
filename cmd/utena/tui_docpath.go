package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

const tuiDocLimit = 1 << 20

const (
	tuiDocNotPath = "Shown as given: not a local file path."
	tuiDocNotMD   = "Shown as given: not a .md file."
)

var (
	errDocNotFound   = errors.New("file not found")
	errDocDenied     = errors.New("permission denied")
	errDocNotRegular = errors.New("not a regular file")
	errDocNotMD      = errors.New("not a .md file")
)

type tuiDocTooLarge struct{ size int64 }

func (e tuiDocTooLarge) Error() string { return "too large to open" }

func tuiScheme(s string) (string, bool) {
	for i := 0; i < len(s); i++ {
		c := s[i]
		letter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		switch {
		case c == ':' && i > 0:
			return s[:i], true
		case letter:
		case i > 0 && (c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.'):
		default:
			return "", false
		}
	}
	return "", false
}

func tuiIsMD(path string) bool {
	base := filepath.Base(path)
	return len(base) > 3 && strings.EqualFold(base[len(base)-3:], ".md")
}

var tuiPathInText = regexp.MustCompile("(^|[\\s(\"'`])(?:~|\\.{1,2})?/(?:[^\\s/\"'`()<>]+/)+([^\\s/\"'`()<>]+)")

// tuiNames shows a file path inside text as its file name.
func tuiNames(s string) string {
	return tuiPathInText.ReplaceAllString(s, "$1$2")
}

// tuiShowName is a link as a row shows it: a URL as given, a file path as its file name.
func tuiShowName(link string) string {
	if _, ok := tuiWebURL(link); ok {
		return link
	}
	if _, ok := tuiScheme(link); ok && !strings.HasPrefix(strings.ToLower(link), "file:") {
		return link
	}
	if strings.Contains(link, "/") && !strings.ContainsAny(link, " \t") {
		return filepath.Base(strings.TrimRight(link, "/"))
	}
	return link
}

func tuiSafeText(s string) string {
	return strings.Map(func(r rune) rune {
		if tuiUnsafeRune(r) {
			return -1
		}
		return r
	}, s)
}

func tuiDocPath(link, home, cwd string) (path, reason string) {
	if link == "" || strings.IndexFunc(link, tuiUnsafeRune) >= 0 {
		return "", tuiDocNotPath
	}
	p := link
	if scheme, ok := tuiScheme(link); ok {
		if !strings.EqualFold(scheme, "file") || !strings.HasPrefix(link[len(scheme):], ":///") {
			return "", tuiDocNotPath
		}
		p = strings.ReplaceAll(link[len(scheme)+3:], "%20", " ")
		if strings.Contains(p, "%") {
			return "", tuiDocNotPath
		}
	}
	switch {
	case strings.HasPrefix(p, "~/"):
		if home == "" {
			return "", tuiDocNotPath
		}
		p = filepath.Join(home, p[2:])
	case strings.HasPrefix(p, "~"):
		return "", tuiDocNotPath
	case !filepath.IsAbs(p):
		if cwd == "" {
			return "", tuiDocNotPath
		}
		p = filepath.Join(cwd, p)
	}
	p = filepath.Clean(p)
	if !tuiIsMD(p) {
		return "", tuiDocNotMD
	}
	return p, ""
}

func tuiMiddleCut(path string, w int) string {
	if ansi.StringWidth(path) <= w {
		return path
	}
	dir, name := filepath.Dir(path), filepath.Base(path)
	if dir == "." {
		return name
	}
	dir += string(filepath.Separator)
	room := w - ansi.StringWidth(name) - 1
	if room < 2 {
		return name
	}
	head := room / 2
	tail := room - head
	return ansi.Truncate(dir, head, "") + "…" + ansi.TruncateLeft(dir, ansi.StringWidth(dir)-tail, "") + name
}

func tuiDocFailure(err error, path string) string {
	const lead = "Shown as given: "
	var big tuiDocTooLarge
	switch {
	case errors.Is(err, errDocNotFound):
		return lead + "file not found: " + path
	case errors.Is(err, errDocDenied):
		return lead + "cannot read it (permission denied)."
	case errors.Is(err, errDocNotRegular):
		return lead + "not a regular file."
	case errors.Is(err, errDocNotMD):
		return lead + "the link points to a file that is not .md."
	case errors.As(err, &big):
		return fmt.Sprintf("%stoo large to open (%d bytes, limit 1 MiB).", lead, big.size)
	}
	return lead + "cannot read it (" + tuiSafeText(err.Error()) + ")."
}

func readLocalDoc(ctx context.Context, path string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, docOpenError(err)
	}
	if !tuiIsMD(real) {
		return nil, errDocNotMD
	}
	info, err := os.Stat(real)
	if err != nil {
		return nil, docOpenError(err)
	}
	if !info.Mode().IsRegular() {
		return nil, errDocNotRegular
	}
	f, err := os.OpenFile(real, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, docOpenError(err)
	}
	defer func() { _ = f.Close() }()
	info, err = f.Stat()
	if err != nil {
		return nil, docOpenError(err)
	}
	if !info.Mode().IsRegular() {
		return nil, errDocNotRegular
	}
	if info.Size() > tuiDocLimit {
		return nil, tuiDocTooLarge{size: info.Size()}
	}
	data, err := io.ReadAll(io.LimitReader(f, tuiDocLimit+1))
	if err != nil {
		return nil, docOpenError(err)
	}
	if len(data) > tuiDocLimit {
		return nil, tuiDocTooLarge{size: int64(len(data))}
	}
	return data, nil
}

func docOpenError(err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return errDocNotFound
	case errors.Is(err, fs.ErrPermission):
		return errDocDenied
	}
	return err
}

func tuiUnsafeRune(r rune) bool {
	switch {
	case unicode.IsControl(r):
		return true
	case r == 0x061C || r == 0x200E || r == 0x200F:
		return true
	case r >= 0x202A && r <= 0x202E || r >= 0x2066 && r <= 0x2069:
		return true
	}
	return false
}
