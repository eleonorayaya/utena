package bdcontract_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/config"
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
