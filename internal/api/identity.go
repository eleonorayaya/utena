package api

import (
	"context"
	"regexp"
)

type (
	subjectKey  struct{}
	usernameKey struct{}
)

var personPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]{0,62}$`)

func PersonPattern() *regexp.Regexp { return personPattern }

func WithSubject(ctx context.Context, subject string) context.Context {
	return context.WithValue(ctx, subjectKey{}, subject)
}

func Subject(ctx context.Context) string {
	s, _ := ctx.Value(subjectKey{}).(string)
	return s
}

func WithUsername(ctx context.Context, username string) context.Context {
	return context.WithValue(ctx, usernameKey{}, username)
}

func Username(ctx context.Context) string {
	s, _ := ctx.Value(usernameKey{}).(string)
	return s
}
