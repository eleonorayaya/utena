package host_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/host"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

type harness struct {
	db      *database.DB
	service *host.Service
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	db := testsupport.NewMigratedDB(t)
	return &harness{db: db, service: host.NewService(host.NewStore(db))}
}

func category(t *testing.T, err error) apperror.Category {
	t.Helper()
	var appErr *apperror.Error
	require.ErrorAs(t, err, &appErr)
	return appErr.Category
}

func TestService_AddsAndGetsAHost(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := context.Background()

	created, err := h.service.Create(ctx, "lab", "ssh://u@lab")
	require.NoError(t, err)
	got, err := h.service.Get(ctx, "lab")
	require.NoError(t, err)

	assert.Equal(t, api.Host{Name: "lab", Endpoint: "ssh://u@lab"}, created)
	assert.Equal(t, created, got)
}

func TestStore_Service_ListsInByteOrderOfName(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := context.Background()
	for _, name := range []string{"b", "ab", "a1", "a-c", "a-b"} {
		_, err := h.service.Create(ctx, name, "unix:///x/"+name+".sock")
		require.NoError(t, err)
	}

	hosts, err := h.service.List(ctx)
	require.NoError(t, err)

	var names []string
	for _, x := range hosts {
		names = append(names, x.Name)
	}
	assert.Equal(t, []string{"a-b", "a-c", "a1", "ab", "b"}, names)
}

func TestService_ListsNothingAsAnEmptyList(t *testing.T) {
	t.Parallel()

	hosts, err := newHarness(t).service.List(context.Background())

	require.NoError(t, err)
	assert.NotNil(t, hosts)
	assert.Empty(t, hosts)
}

func TestStore_Service_RefusesADuplicateName(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := context.Background()
	_, err := h.service.Create(ctx, "lab", "unix:///a.sock")
	require.NoError(t, err)

	_, err = h.service.Create(ctx, "lab", "unix:///b.sock")

	assert.ErrorIs(t, err, host.ErrExists)
	assert.Equal(t, apperror.Conflict, category(t, err))
}

func TestService_RefusesBadNamesAndEndpoints(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	tests := []struct{ name, endpoint string }{
		{"Bad_Name", "unix:///a.sock"},
		{"-x", "unix:///a.sock"},
		{"", "unix:///a.sock"},
		{"a b", "unix:///a.sock"},
		{"ok", "ftp://x"},
		{"ok", "h:22"},
		{"ok", "has space://x"},
		{"ok", "ssh://h/a b"},
		{"ok", "ssh://h\n"},
		{"ok", ""},
		{"ok", "ssh://u:p@h"},
		{"ok", "ssh://"},
		{"ok", "host"},
	}
	for _, tt := range tests {
		_, err := h.service.Create(context.Background(), tt.name, tt.endpoint)

		require.Error(t, err, "%q %q", tt.name, tt.endpoint)
		assert.Equal(t, apperror.Invalid, category(t, err), "%q %q", tt.name, tt.endpoint)
	}
	hosts, err := h.service.List(context.Background())
	require.NoError(t, err)
	assert.Empty(t, hosts)
}

func TestService_AcceptsTheEndpointForms(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	endpoints := []string{
		"ssh://u@lab",
		"ssh://u@lab:2222",
		"unix:///Users/me/Library/Application%20Support/rex/server.sock",
		"http://127.0.0.1:9000",
		"https://rex.example.com",
		"ssh://u@h",
	}
	for i, endpoint := range endpoints {
		_, err := h.service.Create(context.Background(), "h"+string(rune('a'+i)), endpoint)

		assert.NoError(t, err, endpoint)
	}
}

func TestService_DeletesAHostAndReportsAnUnknownOne(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := context.Background()
	_, err := h.service.Create(ctx, "lab", "unix:///a.sock")
	require.NoError(t, err)

	require.NoError(t, h.service.Delete(ctx, "lab"))

	_, err = h.service.Get(ctx, "lab")
	assert.ErrorIs(t, err, host.ErrNotFound)
	assert.Equal(t, apperror.NotFound, category(t, err))
	err = h.service.Delete(ctx, "lab")
	assert.ErrorIs(t, err, host.ErrNotFound)
	_, err = h.service.Get(ctx, "Bad_Name")
	assert.Equal(t, apperror.Invalid, category(t, err))
}

func TestStore_Service_RefusesToDeleteAHostWithAWorkspace(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := context.Background()
	_, err := h.service.Create(ctx, "lab", "unix:///a.sock")
	require.NoError(t, err)
	var row model.Host
	require.NoError(t, h.db.Gorm().Where("name = ?", "lab").Take(&row).Error)
	require.NoError(t, h.db.Gorm().Create(&model.Workspace{Name: "w", HostID: row.ID}).Error)

	err = h.service.Delete(ctx, "lab")

	assert.ErrorIs(t, err, host.ErrHasWorkspaces)
	assert.Equal(t, apperror.Conflict, category(t, err))
	got, err := h.service.Get(ctx, "lab")
	require.NoError(t, err)
	assert.Equal(t, "lab", got.Name)
	var workspaces int64
	require.NoError(t, h.db.Gorm().Model(&model.Workspace{}).Count(&workspaces).Error)
	assert.EqualValues(t, 1, workspaces)
}
