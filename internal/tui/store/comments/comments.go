// Package comments is the store of the inline comments on versions of artifacts: for each version its threads
// and the last error of reading them, the drafts being written, changed or removed, and its own calls to the
// server. After a draft is added, edited or deleted, or a thread is replied to or resolved, the store reads the version again. It imports api and
// store/fetch, nothing else from internal/tui.
package comments

import (
	"context"
	"maps"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/store/fetch"
)

// Ref is one version of one artifact of an item.
type Ref struct {
	Item, Name string
	Version    int
}

// Listed answers List.
type Listed struct {
	Ref
	Comments []api.Comment
	Err      error
}

// Added answers Add, Edited answers Edit, Deleted answers Delete, Replied answers Reply and Resolved answers Resolve.
type (
	Replied struct {
		Ref
		Err error
	}
	Resolved struct {
		Ref
		Err error
	}
	Added struct {
		Ref
		Err error
	}
	Edited struct {
		Ref
		Err error
	}
	Deleted struct {
		Ref
		Err error
	}
)

// ListMsg asks the frame to read the comments of a version through the store.
type ListMsg struct{ Ref }

// AddMsg asks the frame to write a draft on lines From..To of a version.
type AddMsg struct {
	Ref
	From, To int
	Body     string
}

// EditMsg asks the frame to change the text of draft Number, which sits on Ref.
type EditMsg struct {
	Ref
	Number int
	Body   string
}

// DeleteMsg asks the frame to remove draft Number, which sits on Ref.
type DeleteMsg struct {
	Ref
	Number int
}

// ReplyMsg asks the frame to reply to thread Number, which sits on Ref.
type ReplyMsg struct {
	Ref
	Number int
	Body   string
}

// ResolveMsg asks the frame to mark thread Number, which sits on Ref, resolved.
type ResolveMsg struct {
	Ref
	Number int
}

// SendMsg asks the frame to send the drafts on an item as one review; with SendBack the item goes back, Body being
// the reason.
type SendMsg struct {
	Item, Body string
	SendBack   bool
}

// Sent answers Send.
type Sent struct {
	Item     string
	SendBack bool
	Err      error
}

// Entry is what the store holds for one version: its threads and why the last read failed.
type Entry struct {
	Data []api.Comment
	Err  error
}

// Store holds the comments. It is a value owned by whoever builds the pages; its methods return the new store
// and the command that calls the server, and Update applies the answer.
type Store struct {
	client  Client
	lists   map[Ref]Entry
	pending map[Ref]int     // the drafts of each version waiting on the server
	sending map[string]bool // the items whose review waits on the server
	fetch   fetch.State
}

// New is an empty store that calls the server through c; with a nil c it only applies the messages it is given.
func New(c Client) Store { return Store{client: c} }

// List reads the comments of the version.
func (s Store) List(v Ref) (Store, tea.Cmd) {
	c := s.client
	return s, call(c, func() tea.Msg {
		l, err := c.List(context.Background(), v.Item, v.Name, v.Version)
		return Listed{Ref: v, Comments: l, Err: err}
	})
}

// Add writes a draft on lines from..to of the version.
func (s Store) Add(v Ref, from, to int, body string) (Store, tea.Cmd) {
	c := s.client
	return s.start(v), call(c, func() tea.Msg {
		return Added{Ref: v, Err: c.Add(context.Background(), v.Item, v.Name, v.Version, from, to, body)}
	})
}

// Edit changes the text of a draft that sits on the version.
func (s Store) Edit(v Ref, number int, body string) (Store, tea.Cmd) {
	c := s.client
	return s.start(v), call(c, func() tea.Msg {
		return Edited{Ref: v, Err: c.Edit(context.Background(), v.Item, number, body)}
	})
}

// Delete removes a draft that sits on the version.
func (s Store) Delete(v Ref, number int) (Store, tea.Cmd) {
	c := s.client
	return s.start(v), call(c, func() tea.Msg {
		return Deleted{Ref: v, Err: c.Delete(context.Background(), v.Item, number)}
	})
}

// Reply adds a reply to a thread that sits on the version.
func (s Store) Reply(v Ref, number int, body string) (Store, tea.Cmd) {
	c := s.client
	return s.start(v), call(c, func() tea.Msg {
		return Replied{Ref: v, Err: c.Reply(context.Background(), v.Item, number, body)}
	})
}

// Resolve marks a thread that sits on the version resolved.
func (s Store) Resolve(v Ref, number int) (Store, tea.Cmd) {
	c := s.client
	return s.start(v), call(c, func() tea.Msg {
		return Resolved{Ref: v, Err: c.Resolve(context.Background(), v.Item, number)}
	})
}

// Send sends the drafts on the item as one review, unless one is already on its way.
func (s Store) Send(item, body string, sendBack bool) (Store, tea.Cmd) {
	c := s.client
	if c == nil || s.sending[item] {
		return s, nil
	}
	s.sending = set(s.sending, item, true)
	return s, func() tea.Msg {
		_, err := c.Send(context.Background(), item, body, sendBack)
		return Sent{Item: item, SendBack: sendBack, Err: err}
	}
}

// start marks a draft of the version as waiting on the server, when there is a server to answer.
func (s Store) start(v Ref) Store {
	if s.client == nil {
		return s
	}
	s.pending = set(s.pending, v, s.pending[v]+1)
	return s
}

// Update applies the answers to the store's calls; a draft that was written, changed or removed makes the store
// read its version again.
func (s Store) Update(msg tea.Msg) (Store, tea.Cmd) {
	switch msg := msg.(type) {
	case Listed:
		s.lists = set(s.lists, msg.Ref, Entry{Data: msg.Comments, Err: msg.Err})
		return s.settle(msg.Err), nil
	case Sent:
		s.sending = set(s.sending, msg.Item, false)
		if msg.Err != nil {
			return s, nil
		}
		var cmds []tea.Cmd
		var cmd tea.Cmd
		for v := range s.lists {
			if v.Item == msg.Item {
				s, cmd = s.List(v)
				cmds = append(cmds, cmd)
			}
		}
		return s, tea.Batch(cmds...)
	case Added:
		return s.finish(msg.Ref, msg.Err)
	case Edited:
		return s.finish(msg.Ref, msg.Err)
	case Deleted:
		return s.finish(msg.Ref, msg.Err)
	case Replied:
		return s.finish(msg.Ref, msg.Err)
	case Resolved:
		return s.finish(msg.Ref, msg.Err)
	}
	return s, nil
}

// finish ends the wait of a draft, reply or resolve and reads the version again when it worked.
func (s Store) finish(v Ref, err error) (Store, tea.Cmd) {
	s.pending = set(s.pending, v, max(s.pending[v]-1, 0))
	if err != nil {
		return s, nil
	}
	return s.List(v)
}

// settle records a read in the fetch state. A good read clears the error only when no other version is still
// failed.
func (s Store) settle(err error) Store {
	if err != nil {
		s.fetch = s.fetch.Fail(err)
		return s
	}
	for _, e := range s.lists {
		if e.Err != nil {
			return s
		}
	}
	s.fetch = s.fetch.OK()
	return s
}

// Retry reads again every version whose read failed, and only those.
func (s Store) Retry() (Store, tea.Cmd) {
	var cmds []tea.Cmd
	var cmd tea.Cmd
	for v, e := range s.lists {
		if e.Err != nil {
			s, cmd = s.List(v)
			cmds = append(cmds, cmd)
		}
	}
	return s, tea.Batch(cmds...)
}

// Fetch is how the reads went: the last error and the last good time.
func (s Store) Fetch() fetch.State { return s.fetch }

// Sending reports whether the review of the item is waiting on the server.
func (s Store) Sending(item string) bool { return s.sending[item] }

// InFlight reports whether a draft of the version is waiting on the server.
func (s Store) InFlight(v Ref) bool { return s.pending[v] > 0 }

// Of is the comments on the version.
func (s Store) Of(v Ref) Entry { return s.lists[v] }

func call(c Client, f func() tea.Msg) tea.Cmd {
	if c == nil {
		return nil
	}
	return f
}

func set[K comparable, V any](m map[K]V, k K, v V) map[K]V {
	m = maps.Clone(m)
	if m == nil {
		m = map[K]V{}
	}
	m[k] = v
	return m
}
