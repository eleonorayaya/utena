package diff

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/api"
)

const (
	// NamePrefix starts the name of each repo's diff artifact: diff-REPO.
	NamePrefix = "diff-"
	// ContentType is the content type of a diff artifact.
	ContentType = "text/x-diff"
)

// Is reports whether the artifact is the diff of a repo.
func Is(a api.Artifact) bool {
	return strings.HasPrefix(a.Name, NamePrefix) && a.ContentType == ContentType
}

// Repo is the diff of one repo as of one version of its artifact, taken when the agent marked the task done.
type Repo struct {
	Name    string
	Version int
	At      time.Time
	Base    string // the base branch and merge-base commit the diff is taken against, from the artifact header
	Head    string // the head commit
	Files   []File
}

// Fetched answers Fetch.
type Fetched struct {
	Item  string
	Repos []Repo
	Err   error
}

// FetchMsg asks the frame to read the diffs of an item through the store.
type FetchMsg struct{ Item string }

// Entry is what the store holds for one item: its repos' diffs, whether the server is being asked, whether an
// answer has arrived, and why the last one failed. A failed answer keeps the repos of the one before.
type Entry struct {
	Repos   []Repo
	Loading bool
	Loaded  bool
	Err     error
}

// Store holds the diffs. It is a value owned by whoever builds the pages; Fetch returns the new store and the
// command that calls the server, and Update applies the answer.
type Store struct {
	client Client
	items  map[string]Entry
}

// New is an empty store that calls the server through c; with a nil c it only applies the messages it is given.
func New(c Client) Store { return Store{client: c} }

// Fetch reads the diff artifacts of the item (the latest version of each) and parses them.
func (s Store) Fetch(item string) (Store, tea.Cmd) {
	old := s.items[item]
	s.put(item, Entry{Repos: old.Repos, Loaded: old.Loaded, Loading: true})
	c := s.client
	if c == nil {
		return s, nil
	}
	return s, func() tea.Msg {
		repos, err := read(context.Background(), c, item)
		return Fetched{Item: item, Repos: repos, Err: err}
	}
}

func read(ctx context.Context, c Client, item string) ([]Repo, error) {
	list, err := c.List(ctx, item)
	if err != nil {
		return nil, err
	}
	list = slices.DeleteFunc(slices.Clone(list), func(a api.Artifact) bool { return !Is(a) })
	slices.SortFunc(list, func(a, b api.Artifact) int { return strings.Compare(a.Name, b.Name) })
	repos := make([]Repo, 0, len(list))
	for _, a := range list {
		body, err := c.Read(ctx, item, a.Name, a.Version)
		if err != nil {
			return nil, err
		}
		h := ParseHeader(string(body))
		repos = append(repos, Repo{Name: strings.TrimPrefix(a.Name, NamePrefix), Version: a.Version, At: a.CreatedAt, Base: h.Base, Head: h.Head, Files: Parse(string(body))})
	}
	return repos, nil
}

// Update applies the answer to Fetch and ignores every other message.
func (s Store) Update(msg tea.Msg) (Store, tea.Cmd) {
	if m, ok := msg.(Fetched); ok {
		e := Entry{Repos: m.Repos, Loaded: true, Err: m.Err}
		if m.Err != nil {
			e.Repos, e.Loaded = s.items[m.Item].Repos, s.items[m.Item].Loaded
		}
		s.put(m.Item, e)
	}
	return s, nil
}

// Of is what the store holds for the item.
func (s Store) Of(item string) Entry { return s.items[item] }

func (s *Store) put(item string, e Entry) {
	m := maps.Clone(s.items)
	if m == nil {
		m = map[string]Entry{}
	}
	m[item] = e
	s.items = m
}
