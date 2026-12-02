package bd

import (
	"fmt"
	"strings"
)

// redirecting are flags the runner adds or that redirect a call. What bd does
// when one is given twice is unchecked, so none is allowed.
var redirecting = []string{"--directory", "--actor", "--db", "--database", "--global"}

var denySubcommands = map[string]bool{"sql": true, "batch": true, "init": true}

var denyDolt = map[string]bool{"start": true, "stop": true, "status": true, "killall": true}

// deny refuses a call that must never reach bd. Every token is checked, with no
// stop at "--": text equal to a denied token is refused too, which over-refuses
// safely. A short flag is matched attached to its value and inside a cluster.
func deny(args []string) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return fmt.Errorf("%w: the arguments must start with the subcommand", ErrDenied)
	}
	sub := args[0]
	if denySubcommands[sub] {
		return fmt.Errorf("%w: the subcommand %q", ErrDenied, sub)
	}
	for i, tok := range args {
		if reason := denyToken(sub, tok, i); reason != "" {
			return fmt.Errorf("%w: %q %s", ErrDenied, tok, reason)
		}
		if i == 0 {
			continue
		}
		if sub == "epic" && tok == "close-eligible" {
			return fmt.Errorf("%w: %q closes issues without the claim rules", ErrDenied, "epic close-eligible")
		}
		if sub == "dolt" && denyDolt[tok] {
			return fmt.Errorf("%w: %q controls the Dolt server", ErrDenied, "dolt "+tok)
		}
	}
	return nil
}

func denyToken(sub, tok string, index int) string {
	for _, name := range redirecting {
		if isLong(tok, name) {
			return "redirects the call"
		}
	}
	if isLong(tok, "--force") {
		return "forces past a safety check"
	}
	if hasShort(tok, 'C') {
		return "redirects the call"
	}
	if hasShort(tok, 'f') && sub != "create" && sub != "new" {
		return "is force or fix outside create"
	}
	if sub == "update" && index > 0 && (isLong(tok, "--status") || hasShort(tok, 's')) {
		return "skips the claim rules"
	}
	return ""
}

func isLong(tok, name string) bool {
	return tok == name || strings.HasPrefix(tok, name+"=")
}

// hasShort reports whether tok is a short-flag token (one dash) that contains
// the letter, alone, attached to a value or in a cluster.
func hasShort(tok string, letter byte) bool {
	return len(tok) > 1 && tok[0] == '-' && tok[1] != '-' && strings.IndexByte(tok[1:], letter) >= 0
}
