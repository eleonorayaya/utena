package project_test

import (
	"context"
	"net/http"
	"sort"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/project"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

func (h *harness) prefixOf(name string) string {
	h.t.Helper()
	var p model.Project
	require.NoError(h.t, h.utena.DB.Gorm().Where("name = ?", name).Take(&p).Error)
	return p.Prefix
}

func seedHost(t *testing.T) (*project.Store, model.Host, func(name, prefix string)) {
	t.Helper()
	db := testsupport.NewMigratedDB(t)
	host := model.Host{Name: "box", Endpoint: "unix:///box"}
	require.NoError(t, db.Gorm().Create(&host).Error)
	store := project.NewStore(db)
	return store, host, func(name, prefix string) {
		require.NoError(t, store.Create(context.Background(), &model.Project{Name: name, Prefix: prefix, HostID: host.ID}, nil))
	}
}

func TestController_ThePrefixDefaultsToTheNameAndUtenaIsUt(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	status, body := h.create("box", `{"name":"alpha"}`)
	require.Equal(t, http.StatusCreated, status, body)
	status, body = h.create("box", `{"name":"utena","repos":[]}`)
	require.Equal(t, http.StatusCreated, status, body)
	assert.JSONEq(t, `{"project":{"name":"utena","prefix":"ut","host":"box","repos":[]}}`, body)

	assert.Equal(t, "alpha", h.prefixOf("alpha"))
	assert.Equal(t, "ut", h.prefixOf("utena"))
	var rows []model.IDCounter
	require.NoError(t, h.utena.DB.Gorm().Order("prefix").Find(&rows).Error)
	assert.Equal(t, []model.IDCounter{{Prefix: "alpha"}, {Prefix: "ut"}}, rows)
}

func TestController_APrefixIsGivenOrRefused(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	status, body := h.create("box", `{"name":"alpha","prefix":"al"}`)
	require.Equal(t, http.StatusCreated, status, body)
	assert.Equal(t, "al", h.prefixOf("alpha"))

	tests := map[string]struct {
		body   string
		status int
		msg    string
	}{
		"upper case":    {`{"name":"beta","prefix":"Be"}`, http.StatusBadRequest, "PREFIX"},
		"digit first":   {`{"name":"beta","prefix":"1b"}`, http.StatusBadRequest, "PREFIX"},
		"too long":      {`{"name":"beta","prefix":"abcdefghijklmnopqrstu"}`, http.StatusBadRequest, "PREFIX"},
		"trailing dash": {`{"name":"beta","prefix":"be-"}`, http.StatusBadRequest, "PREFIX"},
		"counter tail":  {`{"name":"beta","prefix":"be-7"}`, http.StatusBadRequest, "PREFIX"},
		"taken":         {`{"name":"beta","prefix":"al"}`, http.StatusConflict, "alpha"},
		"ut is utena's": {`{"name":"beta","prefix":"ut"}`, http.StatusConflict, "reserved"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			status, body := h.create("box", tc.body)
			assert.Equal(t, tc.status, status, body)
			_, msg := message(t, body)
			assert.Contains(t, msg, tc.msg)
		})
	}
	assert.Equal(t, int64(1), h.count("projects"))
	assert.Equal(t, int64(1), h.count("id_counters"))
}

func TestController_ANameThatIsNoPrefixGetsAnUnusedOneAndItsCounter(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	for _, name := range []string{"9lives", "web-2", "9more"} {
		status, body := h.create("box", `{"name":"`+name+`"}`)
		require.Equal(t, http.StatusCreated, status, body)
	}

	assert.Equal(t, "p1", h.prefixOf("9lives"))
	assert.Equal(t, "web", h.prefixOf("web-2"))
	assert.Equal(t, "p2", h.prefixOf("9more"))
	assert.Equal(t, int64(3), h.count("id_counters"))
}

func TestController_ADerivedPrefixThatIsTakenOrUtGivesTheNextFreeOne(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	status, body := h.create("box", `{"name":"alpha","prefix":"beta"}`)
	require.Equal(t, http.StatusCreated, status, body)

	for _, name := range []string{"beta", "ut", "gamma"} {
		status, body := h.create("box", `{"name":"`+name+`"}`)
		require.Equal(t, http.StatusCreated, status, body)
	}

	assert.Equal(t, "p1", h.prefixOf("beta"))
	assert.Equal(t, "p2", h.prefixOf("ut"))
	assert.Equal(t, "gamma", h.prefixOf("gamma"))
	assert.Equal(t, int64(4), h.count("id_counters"))
}

func TestController_ANameThatIsNoPrefixKeepsItsPrefixWhenMadeAgain(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	status, body := h.create("box", `{"name":"9lives"}`)
	require.Equal(t, http.StatusCreated, status, body)

	status, body = h.create("box", `{"name":"9lives"}`)

	assert.Equal(t, http.StatusConflict, status, body)
	assert.Equal(t, "p1", h.prefixOf("9lives"))
	assert.Equal(t, int64(1), h.count("id_counters"))
}

func TestController_ATakenNameOnAnotherHostIsRefusedWhateverThePrefix(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	status, body := h.create("box", `{"name":"alpha"}`)
	require.Equal(t, http.StatusCreated, status, body)

	for _, req := range []string{`{"name":"alpha"}`, `{"name":"alpha","prefix":"al"}`} {
		status, body = h.create("lab", req)
		assert.Equal(t, http.StatusConflict, status, body)
		_, msg := message(t, body)
		assert.Contains(t, msg, "another host")
	}
	assert.Equal(t, int64(1), h.count("projects"))
	assert.Equal(t, int64(1), h.count("id_counters"))
}

func TestController_TheListCarriesThePrefix(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	status, body := h.create("box", `{"name":"alpha","prefix":"al"}`)
	require.Equal(t, http.StatusCreated, status, body)

	status, body = h.do(http.MethodGet, "/hosts/box/projects", "")

	assert.Equal(t, http.StatusOK, status, body)
	assert.JSONEq(t, `{"projects":[{"name":"alpha","prefix":"al","host":"box","repos":[]}]}`, body)
}

func TestController_ARemovedProjectsPrefixKeepsItsCounter(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	store := project.NewStore(h.utena.DB)
	status, body := h.create("box", `{"name":"alpha"}`)
	require.Equal(t, http.StatusCreated, status, body)
	for i := 0; i < 3; i++ {
		_, _, err := store.NextSeq(context.Background(), "alpha")
		require.NoError(t, err)
	}
	status, body = h.do(http.MethodDelete, "/hosts/box/projects/alpha", "")
	require.Equal(t, http.StatusNoContent, status, body)

	status, body = h.create("box", `{"name":"alpha"}`)
	require.Equal(t, http.StatusCreated, status, body)
	prefix, seq, err := store.NextSeq(context.Background(), "alpha")

	require.NoError(t, err)
	assert.Equal(t, "alpha", prefix)
	assert.Equal(t, int64(4), seq)
}

func TestStore_NextSeqCountsFromOneAndRefusesAnUnknownProject(t *testing.T) {
	t.Parallel()
	store, host, _ := seedHost(t)
	require.NoError(t, store.Create(context.Background(), &model.Project{Name: "bare", HostID: host.ID}, nil))
	require.NoError(t, store.Create(context.Background(), &model.Project{Name: "beta", Prefix: "be", HostID: host.ID}, nil))

	_, _, err := store.NextSeq(context.Background(), "bare")
	assert.ErrorIs(t, err, project.ErrNotFound)
	_, _, err = store.NextSeq(context.Background(), "ghost")
	assert.ErrorIs(t, err, project.ErrNotFound)
	prefix, seq, err := store.NextSeq(context.Background(), "beta")
	require.NoError(t, err)
	assert.Equal(t, "be", prefix)
	assert.Equal(t, int64(1), seq)
}

func TestStore_ConcurrentNextSeqHandsEachNumberOnce(t *testing.T) {
	t.Parallel()
	store, _, add := seedHost(t)
	add("alpha", "al")
	add("beta", "be")

	const workers, each = 8, 25
	var mu sync.Mutex
	got := map[string][]int64{}
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for w := 0; w < workers; w++ {
		name := []string{"alpha", "beta"}[w%2]
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < each; i++ {
				prefix, seq, err := store.NextSeq(context.Background(), name)
				if err != nil {
					errs <- err
					return
				}
				mu.Lock()
				got[prefix] = append(got[prefix], seq)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}
	for _, prefix := range []string{"al", "be"} {
		seqs := got[prefix]
		sort.Slice(seqs, func(i, j int) bool { return seqs[i] < seqs[j] })
		want := make([]int64, 4*each)
		for i := range want {
			want[i] = int64(i + 1)
		}
		assert.Equal(t, want, seqs, prefix)
	}
}
