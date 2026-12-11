package api

import (
	"context"
	"os/user"
	"regexp"
	"sync"
)

type (
	subjectKey  struct{}
	usernameKey struct{}
	tokenKey    struct{}
	pathKey     struct{}
)

var personPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]{0,62}$`)

func PersonPattern() *regexp.Regexp { return personPattern }

var (
	osUsername = sync.OnceValue(func() string {
		u, err := user.Current()
		if err != nil {
			return ""
		}
		return u.Username
	})
	// CurrentUser is where the client learns the name of the user it runs as; tests replace it.
	CurrentUser = osUsername
)

// OSUsername is the name of the user the process runs as, or "" when it is not a valid person name.
func OSUsername() string {
	if name := CurrentUser(); personPattern.MatchString(name) {
		return name
	}
	return ""
}

func WithSubject(ctx context.Context, subject string) context.Context {
	return context.WithValue(ctx, subjectKey{}, subject)
}

func Subject(ctx context.Context) string {
	s, _ := ctx.Value(subjectKey{}).(string)
	return s
}

// WithAgentToken carries the Utena-Agent-Token header of the request.
func WithAgentToken(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, tokenKey{}, token)
}

func AgentToken(ctx context.Context) string {
	s, _ := ctx.Value(tokenKey{}).(string)
	return s
}

// WithRequestPath carries the path of the request, for what is logged about it.
func WithRequestPath(ctx context.Context, path string) context.Context {
	return context.WithValue(ctx, pathKey{}, path)
}

func RequestPath(ctx context.Context) string {
	s, _ := ctx.Value(pathKey{}).(string)
	return s
}

func WithUsername(ctx context.Context, username string) context.Context {
	return context.WithValue(ctx, usernameKey{}, username)
}

func Username(ctx context.Context) string {
	s, _ := ctx.Value(usernameKey{}).(string)
	return s
}
