package agents

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"
)

const PollEvery = 5 * time.Second

type Listed struct {
	Agents []Agent
	Err    error
	seq    uint64
}

type Polled struct{}

type Store struct {
	client  Client
	list    []Agent
	loading bool
	loaded  bool
	at      time.Time
	err     error
	sent    uint64
	applied uint64
}

func New(c Client) Store { return Store{client: c} }

func (s Store) Init() (Store, tea.Cmd) { return s.poll() }

func (s Store) Refresh() (Store, tea.Cmd) {
	if s.client == nil {
		return s, nil
	}
	s.sent++
	s.loading = true
	seq, c := s.sent, s.client
	return s, func() tea.Msg {
		list, err := c.List(context.Background())
		return Listed{Agents: list, Err: err, seq: seq}
	}
}

func (s Store) Update(msg tea.Msg) (Store, tea.Cmd) {
	switch msg := msg.(type) {
	case Polled:
		return s.poll()
	case Listed:
		if msg.seq < s.applied {
			return s, nil
		}
		s.applied = msg.seq
		s.loading = msg.seq < s.sent
		s.err = msg.Err
		if msg.Err == nil {
			s.at = time.Now()
		}
		if msg.Err == nil || msg.Agents != nil {
			s.list, s.loaded = msg.Agents, true
		}
	}
	return s, nil
}

func (s Store) poll() (Store, tea.Cmd) {
	s, refresh := s.Refresh()
	if refresh == nil {
		return s, nil
	}
	return s, tea.Batch(refresh, tea.Tick(PollEvery, func(time.Time) tea.Msg { return Polled{} }))
}

func (s Store) Items() []Agent { return s.list }

func (s Store) Loading() bool { return s.loading }

func (s Store) Loaded() bool { return s.loaded }

func (s Store) Refreshed() time.Time { return s.at }

func (s Store) Err() error { return s.err }
