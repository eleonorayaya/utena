package api_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/api"
)

func TestValidateLink_OnlyAnAbsoluteHTTPURLOnOneLineGoesThrough(t *testing.T) {
	t.Parallel()

	for _, ok := range []string{"http://a.example", "HTTPS://a.example/x?y=1#z", "https://github.com/o/r/pull/7", "http://127.0.0.1:8080/p"} {
		assert.NoError(t, api.ValidateLink(ok), ok)
	}
	long := "https://a.example/" + strings.Repeat("x", api.MaxLinkBytes-len("https://a.example/"))
	assert.NoError(t, api.ValidateLink(long), "exactly the limit")
	for name, bad := range map[string]string{
		"empty":            "",
		"one byte over":    long + "x",
		"no scheme":        "a.example/x",
		"ftp":              "ftp://a.example",
		"javascript":       "javascript:alert(1)",
		"file":             "file:///etc/passwd",
		"an option":        "--help",
		"no host":          "http://",
		"no host with a /": "https:///x",
		"a space":          "https://a.example/ x",
		"a leading space":  " https://a.example",
		"a line break":     "https://a.example/\nx",
		"a tab":            "https://a.example/\tx",
		"an escape":        "https://a.example/\x1b[0m",
		"a bidi mark":      "https://a.example/\xe2\x80\xaex",
	} {
		assert.Error(t, api.ValidateLink(bad), name)
	}
}

func TestValidateLinks_AtMostTwentyAndEachChecked(t *testing.T) {
	t.Parallel()

	var links []string
	for i := 0; i < api.MaxLinks; i++ {
		links = append(links, "https://a.example/"+string(rune('a'+i)))
	}
	assert.NoError(t, api.ValidateLinks(links))
	assert.Error(t, api.ValidateLinks(append(links, "https://a.example/z")))
	assert.Error(t, api.ValidateLinks([]string{"https://a.example", "nope"}))
	assert.NoError(t, api.ValidateLinks(nil))
}
