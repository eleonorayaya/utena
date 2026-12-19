package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"unicode"
)

const (
	// MaxLinks is the most links one item holds.
	MaxLinks = 20
	// MaxLinkBytes is the longest link.
	MaxLinkBytes = 2000
)

// WorkLinksRequest changes the links of an item: Remove is applied first, then Add.
type WorkLinksRequest struct {
	Add    []string `json:"add,omitempty"`
	Remove []string `json:"remove,omitempty"`
}

// ValidateLink checks one link: an absolute http or https URL with a host, on one line, with no
// space or control character, at most MaxLinkBytes long.
func ValidateLink(link string) error {
	switch {
	case link == "":
		return errors.New("LINK must not be empty")
	case len(link) > MaxLinkBytes:
		return fmt.Errorf("LINK must be at most %d bytes", MaxLinkBytes)
	}
	lower := strings.ToLower(link)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return errors.New("LINK must be an http or https URL")
	}
	if strings.IndexFunc(link, func(r rune) bool { return unsafeLinkRune(r) || unicode.IsSpace(r) }) >= 0 {
		return errors.New("LINK must not contain a space or a control character")
	}
	if u, err := url.Parse(link); err != nil || u.Host == "" {
		return errors.New("LINK must be an absolute URL with a host")
	}
	return nil
}

// ValidateLinks checks each link and that there are at most MaxLinks of them.
func ValidateLinks(links []string) error {
	if len(links) > MaxLinks {
		return fmt.Errorf("an item holds at most %d links", MaxLinks)
	}
	for _, l := range links {
		if err := ValidateLink(l); err != nil {
			return err
		}
	}
	return nil
}

func unsafeLinkRune(r rune) bool {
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

func (c *Client) EditWorkLinks(ctx context.Context, id string, req WorkLinksRequest) error {
	return c.do(ctx, http.MethodPost, workItemPath(id)+"/links", req, nil)
}
