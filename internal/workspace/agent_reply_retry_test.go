package workspace

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type seqFiles struct {
	Files
	reads []string
	n     int
}

func (f *seqFiles) ReadFile(context.Context, string) (string, error) {
	i := min(f.n, len(f.reads)-1)
	f.n++
	if f.reads[i] == "ERR" {
		return "", errors.New("missing")
	}
	return f.reads[i], nil
}

func TestAwaitClaudeReply_RetriesUntilTheFinalEntryAppears(t *testing.T) {
	t.Parallel()

	user := `{"type":"user","message":{"content":"go"}}` + "\n"
	final := user + `{"type":"assistant","message":{"content":[{"type":"text","text":"done it"}]}}` + "\n"
	files := &seqFiles{reads: []string{"ERR", user, final}}
	s := &Service{files: files}

	require.Equal(t, "done it", s.awaitClaudeReply(context.Background(), "f", time.Second, time.Millisecond))
	require.Equal(t, 3, files.n)
}

func TestAwaitClaudeReply_GivesUpAfterTheBound(t *testing.T) {
	t.Parallel()

	files := &seqFiles{reads: []string{`{"type":"user","message":{"content":"go"}}`}}
	s := &Service{files: files}

	require.Empty(t, s.awaitClaudeReply(context.Background(), "f", 30*time.Millisecond, time.Millisecond))
	require.Greater(t, files.n, 1)
}
