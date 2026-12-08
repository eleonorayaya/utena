package s3objects_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/artifact"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/s3objects"
)

type fakeS3 struct {
	mu      sync.Mutex
	objects map[string]string
	calls   []string
	auth    []string
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, r.Method+" "+r.URL.Path)
	f.auth = append(f.auth, r.Header.Get("Authorization"))
	if !strings.HasPrefix(r.URL.Path, "/bucket") {
		http.Error(w, "not path style", http.StatusBadRequest)
		return
	}
	key := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/bucket"), "/")
	switch {
	case key == "" && (r.Method == http.MethodHead || r.Method == http.MethodGet):
		w.WriteHeader(http.StatusOK)
	case r.Method == http.MethodPut:
		b, _ := io.ReadAll(r.Body)
		if strings.HasPrefix(r.Header.Get("X-Amz-Content-Sha256"), "STREAMING-") {
			b = unchunk(b)
		}
		f.objects[key] = string(b)
		w.Header().Set("ETag", `"e"`)
		w.WriteHeader(http.StatusOK)
	case r.Method == http.MethodGet || r.Method == http.MethodHead:
		body, ok := f.objects[key]
		if !ok {
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(http.StatusNotFound)
			if r.Method == http.MethodGet {
				_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><Error><Code>NoSuchKey</Code><Message>none</Message></Error>`)
			}
			return
		}
		w.Header().Set("ETag", `"e"`)
		w.Header().Set("Last-Modified", "Mon, 07 Dec 2026 10:00:00 GMT")
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, body)
		}
	case r.Method == http.MethodDelete:
		delete(f.objects, key)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func TestBucket_PathStyleSignedCallsAgainstAnS3Server(t *testing.T) {
	t.Parallel()
	fake := &fakeS3{objects: map[string]string{}}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	s := config.Artifacts{}
	s.Defaults()
	s.Store, s.S3Endpoint, s.S3Bucket, s.S3Prefix = config.ArtifactsS3, srv.URL, "bucket", "utena/"
	s.AccessKeyID, s.SecretAccessKey = "AKIDTEST", "secret-test"
	b, err := s3objects.New(s, http.DefaultTransport)
	require.NoError(t, err)
	ctx := context.Background()

	require.NoError(t, b.Ready(ctx))
	require.NoError(t, b.Put(ctx, "k1", strings.NewReader("hello"), 5, "text/plain"))
	r, err := b.Get(ctx, "k1")
	require.NoError(t, err)
	got, err := io.ReadAll(r)
	require.NoError(t, err)
	require.NoError(t, r.Close())
	require.NoError(t, b.Delete(ctx, "k1"))
	_, err = b.Get(ctx, "k1")

	assert.ErrorIs(t, err, artifact.ErrNoObject)
	assert.Equal(t, "hello", string(got))
	assert.Contains(t, fake.calls, "PUT /bucket/utena/k1")
	assert.Contains(t, fake.calls, "DELETE /bucket/utena/k1")
	for _, a := range fake.auth {
		assert.True(t, strings.HasPrefix(a, "AWS4-HMAC-SHA256 Credential=AKIDTEST/"), a)
	}
}

func unchunk(b []byte) []byte {
	var out []byte
	for len(b) > 0 {
		head, rest, ok := bytes.Cut(b, []byte("\r\n"))
		if !ok {
			break
		}
		size, _, _ := strings.Cut(string(head), ";")
		n, err := strconv.ParseInt(size, 16, 64)
		if err != nil || n == 0 || int64(len(rest)) < n {
			break
		}
		out = append(out, rest[:n]...)
		b = bytes.TrimPrefix(rest[n:], []byte("\r\n"))
	}
	return out
}
