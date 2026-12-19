package host_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/host"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

func runStoreContract(t *testing.T, newStore func(t *testing.T) host.Hosts) {
	create := func(t *testing.T, s host.Hosts, name string) model.Host {
		t.Helper()
		h := model.Host{Name: name, Endpoint: "unix:///x/" + name + ".sock"}
		require.NoError(t, s.Create(context.Background(), &h))
		return h
	}
	cases := map[string]func(t *testing.T, s host.Hosts){
		"create gives the host an id and get returns it": func(t *testing.T, s host.Hosts) {
			h := create(t, s, "a")
			require.NotEmpty(t, h.ID)
			got, err := s.Get(context.Background(), "a")
			require.NoError(t, err)
			assert.Equal(t, h.ID, got.ID)
			assert.Equal(t, "unix:///x/a.sock", got.Endpoint)
		},
		"create refuses a duplicate name": func(t *testing.T, s host.Hosts) {
			create(t, s, "a")
			err := s.Create(context.Background(), &model.Host{Name: "a", Endpoint: "unix:///y.sock"})
			assert.ErrorIs(t, err, host.ErrExists)
			all, err := s.List(context.Background())
			require.NoError(t, err)
			assert.Len(t, all, 1)
		},
		"get of an unknown name is not found": func(t *testing.T, s host.Hosts) {
			_, err := s.Get(context.Background(), "nope")
			assert.ErrorIs(t, err, host.ErrNotFound)
		},
		"by ids returns only the hosts asked for": func(t *testing.T, s host.Hosts) {
			a := create(t, s, "a")
			create(t, s, "b")
			c := create(t, s, "c")
			got, err := s.ByIDs(context.Background(), []string{a.ID, c.ID, "unknown"})
			require.NoError(t, err)
			names := []string{}
			for _, h := range got {
				names = append(names, h.Name)
			}
			assert.ElementsMatch(t, []string{"a", "c"}, names)
		},
		"by ids with no ids returns nothing": func(t *testing.T, s host.Hosts) {
			create(t, s, "a")
			got, err := s.ByIDs(context.Background(), nil)
			require.NoError(t, err)
			assert.Empty(t, got)
		},
		"list returns every host": func(t *testing.T, s host.Hosts) {
			none, err := s.List(context.Background())
			require.NoError(t, err)
			assert.Empty(t, none)
			create(t, s, "a")
			create(t, s, "b")
			all, err := s.List(context.Background())
			require.NoError(t, err)
			assert.Len(t, all, 2)
		},
		"delete removes the host and an unknown one is not found": func(t *testing.T, s host.Hosts) {
			ctx := context.Background()
			create(t, s, "a")
			require.NoError(t, s.Delete(ctx, "a"))
			_, err := s.Get(ctx, "a")
			assert.ErrorIs(t, err, host.ErrNotFound)
			assert.ErrorIs(t, s.Delete(ctx, "a"), host.ErrNotFound)
		},
		"a deleted name can be created again with a new id": func(t *testing.T, s host.Hosts) {
			first := create(t, s, "a")
			require.NoError(t, s.Delete(context.Background(), "a"))
			second := create(t, s, "a")
			assert.NotEqual(t, first.ID, second.ID)
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c(t, newStore(t))
		})
	}
}

func TestFakeStore_Contract(t *testing.T) {
	t.Parallel()
	runStoreContract(t, func(*testing.T) host.Hosts { return host.NewFakeStore() })
}

func TestStore_Contract(t *testing.T) {
	t.Parallel()
	runStoreContract(t, func(t *testing.T) host.Hosts { return host.NewStore(testsupport.NewMigratedDB(t)) })
}

func TestFakeStore_FailMakesEveryCallReturnTheErrorAndCallsAreRecorded(t *testing.T) {
	t.Parallel()
	f := host.NewFakeStore()
	boom := errors.New("boom")
	f.Fail(boom)
	ctx := context.Background()

	assert.ErrorIs(t, f.Create(ctx, &model.Host{Name: "a"}), boom)
	_, err := f.Get(ctx, "a")
	assert.ErrorIs(t, err, boom)
	_, err = f.ByIDs(ctx, []string{"x"})
	assert.ErrorIs(t, err, boom)
	assert.Equal(t, []string{"create", "get", "byids"}, f.Calls())

	f.Fail(nil)
	require.NoError(t, f.Create(ctx, &model.Host{Name: "a"}))
}
