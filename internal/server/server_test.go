package server_test

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"syscall"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/health"
	"github.com/eleonorayaya/utena/internal/server"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

type testController struct {
	routes func(chi.Router)
}

func (c testController) Routes() chi.Router {
	r := chi.NewRouter()
	c.routes(r)
	return r
}

func TestNewRouter_PanicIsA500InternalBodyAndTheServerKeepsAnswering(t *testing.T) {
	t.Parallel()
	logger := testsupport.Logger()
	boom := testController{routes: func(r chi.Router) {
		r.Get("/boom", func(http.ResponseWriter, *http.Request) { panic("secret detail") })
	}}
	handler := server.NewRouter(logger, boom, health.NewController(health.NewService(health.Database(testsupport.NewDB(t))), logger))
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	resp, err := http.Get(srv.URL + "/boom")
	require.NoError(t, err)
	body := make([]byte, 512)
	n, _ := resp.Body.Read(body)
	_ = resp.Body.Close()
	assert.Equal(t, 500, resp.StatusCode)
	assert.JSONEq(t, `{"error":{"category":"internal","message":"internal error"}}`, string(body[:n]))
	assert.NotContains(t, string(body[:n]), "secret detail")

	resp, err = http.Get(srv.URL + "/healthz")
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, 200, resp.StatusCode)
}

func TestNewRouter_UnknownRouteIsA404WithTheErrorBody(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()

	server.NewRouter(testsupport.Logger()).ServeHTTP(rec, httptest.NewRequest("GET", "/nope", nil))

	assert.Equal(t, 404, rec.Code)
	assert.JSONEq(t, `{"error":{"category":"not_found","message":"no such route"}}`, rec.Body.String())
}

type running struct {
	addr    string
	started chan struct{}
	release chan struct{}
	result  chan error
}

func start(t *testing.T, shutdown time.Duration) *running {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	r := &running{addr: ln.Addr().String(), started: make(chan struct{}, 1), release: make(chan struct{}), result: make(chan error, 1)}
	t.Cleanup(func() {
		select {
		case <-r.release:
		default:
			close(r.release)
		}
	})
	handler := server.NewRouter(testsupport.Logger(), testController{routes: func(cr chi.Router) {
		cr.Get("/block", func(w http.ResponseWriter, req *http.Request) {
			r.started <- struct{}{}
			<-r.release
		})
		cr.Get("/quick", func(w http.ResponseWriter, req *http.Request) {})
	}})
	go func() { r.result <- server.Run(context.Background(), ln, handler, shutdown, testsupport.Logger()) }()
	require.Eventually(t, func() bool {
		resp, err := http.Get("http://" + r.addr + "/quick")
		if err != nil {
			return false
		}
		_ = resp.Body.Close()
		return true
	}, testsupport.PatientTimeout, 10*time.Millisecond)
	return r
}

func TestRun_SigtermWithNothingInFlightReturnsNil(t *testing.T) {
	r := start(t, 5*time.Second)

	require.NoError(t, syscall.Kill(syscall.Getpid(), syscall.SIGTERM))

	select {
	case err := <-r.result:
		assert.NoError(t, err)
	case <-time.After(testsupport.PatientTimeout):
		t.Fatal("did not stop")
	}
}

func TestRun_SigtermWithARequestInFlightFailsAfterTheShutdownTimeout(t *testing.T) {
	r := start(t, 300*time.Millisecond)
	go func() {
		resp, err := http.Get("http://" + r.addr + "/block")
		if err == nil {
			_ = resp.Body.Close()
		}
	}()
	<-r.started

	begin := time.Now()
	require.NoError(t, syscall.Kill(syscall.Getpid(), syscall.SIGTERM))

	select {
	case err := <-r.result:
		assert.Error(t, err)
		assert.GreaterOrEqual(t, time.Since(begin), 300*time.Millisecond)
		assert.Less(t, time.Since(begin), 3*time.Second)
	case <-time.After(testsupport.PatientTimeout):
		t.Fatal("did not stop")
	}
}
