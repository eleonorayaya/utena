package bdcontract_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/project"
	"github.com/eleonorayaya/utena/internal/testsupport"
	"github.com/eleonorayaya/utena/internal/work"
)

func (r *rig) post(id string) (int, string) {
	r.t.Helper()
	tok, err := os.ReadFile(config.WorkTokenPath(r.work.Dir))
	require.NoError(r.t, err)
	body, _ := json.Marshal(map[string]any{"id": id, "title": "t " + id, "issue_type": "task", "priority": 2, "actor": "owner"})
	req, _ := http.NewRequest(http.MethodPost, "http://"+r.work.ServeAddr+"/v0/beads/issues", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(tok)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(r.t, err)
	defer func() { _ = resp.Body.Close() }()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(out)
}

func TestContract_CreateTakesAnIdOnlyInAnAllowedPrefixAndRefusesADuplicate(t *testing.T) {
	r := newRig(t)

	status, body := r.post("ut-77")
	assert.Equal(t, http.StatusOK, status, body)
	status, body = r.post("p1-1")
	assert.Equal(t, http.StatusBadRequest, status, body)
	assert.Contains(t, body, "force_id_prefix")

	out, err := r.cliRun("owner", "config", "set", "allowed_prefixes", "ut,p1")
	require.NoError(t, err, out)

	status, body = r.post("p1-1")
	assert.Equal(t, http.StatusOK, status, body)
	assert.Contains(t, body, `"id":"p1-1"`)
	status, body = r.post("zz-1")
	assert.Equal(t, http.StatusBadRequest, status, body)
	status, body = r.post("p1-1")
	assert.Equal(t, http.StatusConflict, status, body)
	assert.Contains(t, body, "already_exists")
}

func TestContract_NewGoalTakesNumbersOfItsPrefixAndSkipsAnIdThatExists(t *testing.T) {
	r := newRig(t)
	db := testsupport.NewMigratedDB(t)
	h := model.Host{Name: "box", Endpoint: "unix:///box"}
	require.NoError(t, db.Gorm().Create(&h).Error)
	store := project.NewStore(db)
	require.NoError(t, store.Create(context.Background(), &model.Project{Name: "p1", Prefix: "p1", HostID: h.ID}, nil))
	wc := work.NewClient(r.api, time.Minute)
	svc := project.NewService(store, nil, nil, wc, nil).WithPrefixRegistrar(func(ctx context.Context, prefixes []string) error {
		_, err := r.cli.Run(ctx, "owner", []string{"config", "set", "allowed_prefixes", strings.Join(prefixes, ",")})
		return err
	})
	wc.WithGoalIDs(svc.NextGoalID)
	ctx := context.Background()
	// p1-1 is taken by hand, so the first number the counter gives is skipped.
	out, err := r.cliRun("owner", "config", "set", "allowed_prefixes", "ut,p1")
	require.NoError(t, err, out)
	status, body := r.post("p1-1")
	require.Equal(t, http.StatusOK, status, body)

	first, err := wc.NewGoal(ctx, "owner", "first", "p1", "owner", nil, nil)
	require.NoError(t, err)
	second, err := wc.NewGoal(ctx, "owner", "second", "p1", "owner", nil, nil)
	require.NoError(t, err)
	task, err := wc.NewTask(ctx, "owner", "a task", second, "p1", "owner", nil, nil, nil)
	require.NoError(t, err)

	assert.Equal(t, "p1-2", first)
	assert.Equal(t, "p1-3", second)
	assert.Equal(t, "p1-3.1", task)
}
