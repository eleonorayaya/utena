package main

import "charm.land/bubbles/v2/key"

type tuiKeys struct {
	up         key.Binding
	down       key.Binding
	open       key.Binding
	toggle     key.Binding
	back       key.Binding
	refresh    key.Binding
	help       key.Binding
	quit       key.Binding
	redraw     key.Binding
	pageUp     key.Binding
	pageDn     key.Binding
	top        key.Binding
	bottom     key.Binding
	toNow      key.Binding
	toGoals    key.Binding
	tab        key.Binding
	shiftTab   key.Binding
	filter     key.Binding
	confirm    key.Binding
	docPageUp  key.Binding
	docPageDn  key.Binding
	docHalfUp  key.Binding
	docHalfDn  key.Binding
	docTop     key.Binding
	docBottom  key.Binding
	left       key.Binding
	right      key.Binding
	next       key.Binding
	prev       key.Binding
	read       key.Binding
	linkNext   key.Binding
	linkPrev   key.Binding
	docs       key.Binding
	copy       key.Binding
	editor     key.Binding
	note       key.Binding
	approve    key.Binding
	done       key.Binding
	pause      key.Binding
	goal       key.Binding
	changes    key.Binding
	yes        key.Binding
	editNote   key.Binding
	removeNote key.Binding
	noteAdd    key.Binding
	visual     key.Binding
	noteNext   key.Binding
	notePrev   key.Binding
	newTask    key.Binding
	newGoal    key.Binding
	editTitle  key.Binding
	cancel     key.Binding
}

func newTuiKeys() tuiKeys {
	return tuiKeys{
		up:         key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑ k", "up")),
		down:       key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓ j", "down")),
		open:       key.NewBinding(key.WithKeys("enter"), key.WithHelp("⏎", "open")),
		toggle:     key.NewBinding(key.WithKeys("space", " "), key.WithHelp("space", "expand")),
		back:       key.NewBinding(key.WithKeys("esc", "backspace"), key.WithHelp("esc", "back")),
		refresh:    key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh")),
		help:       key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
		quit:       key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
		redraw:     key.NewBinding(key.WithKeys("ctrl+l"), key.WithHelp("ctrl+l", "redraw")),
		pageUp:     key.NewBinding(key.WithKeys("pgup"), key.WithHelp("pgup", "scroll up")),
		pageDn:     key.NewBinding(key.WithKeys("pgdown"), key.WithHelp("pgdn", "scroll down")),
		top:        key.NewBinding(key.WithKeys("home"), key.WithHelp("home", "top")),
		bottom:     key.NewBinding(key.WithKeys("end"), key.WithHelp("end", "bottom")),
		toNow:      key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "Home")),
		toGoals:    key.NewBinding(key.WithKeys("g"), key.WithHelp("g", "Goals")),
		tab:        key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "other tab")),
		shiftTab:   key.NewBinding(key.WithKeys("shift+tab")),
		filter:     key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter")),
		confirm:    key.NewBinding(key.WithKeys("enter")),
		docPageUp:  key.NewBinding(key.WithKeys("pgup", "ctrl+b", "b"), key.WithHelp("ctrl+b b pgup", "page up")),
		docPageDn:  key.NewBinding(key.WithKeys("pgdown", "ctrl+f", "space", " "), key.WithHelp("ctrl+f space pgdn", "page down")),
		docHalfUp:  key.NewBinding(key.WithKeys("ctrl+u"), key.WithHelp("ctrl+u", "half page up")),
		docHalfDn:  key.NewBinding(key.WithKeys("ctrl+d"), key.WithHelp("ctrl+d", "half page down")),
		docTop:     key.NewBinding(key.WithKeys("home", "g"), key.WithHelp("g home", "top")),
		docBottom:  key.NewBinding(key.WithKeys("end", "G"), key.WithHelp("G end", "bottom")),
		left:       key.NewBinding(key.WithKeys("left", "h"), key.WithHelp("← h", "left")),
		right:      key.NewBinding(key.WithKeys("right", "l"), key.WithHelp("→ l", "right")),
		next:       key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "next match")),
		prev:       key.NewBinding(key.WithKeys("N"), key.WithHelp("N", "previous match")),
		read:       key.NewBinding(key.WithKeys("enter"), key.WithHelp("⏎", "read or open the link")),
		linkNext:   key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "link")),
		linkPrev:   key.NewBinding(key.WithKeys("shift+tab")),
		docs:       key.NewBinding(key.WithKeys("1", "2", "3", "4", "5", "6", "7", "8", "9"), key.WithHelp("1-9", "read")),
		copy:       key.NewBinding(key.WithKeys("Y"), key.WithHelp("Y", "copy")),
		editor:     key.NewBinding(key.WithKeys("ctrl+e"), key.WithHelp("ctrl+e", "editor")),
		note:       key.NewBinding(key.WithKeys("m"), key.WithHelp("m", "note on this line")),
		approve:    key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "approve")),
		done:       key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "done")),
		pause:      key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "pause")),
		goal:       key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "open the goal")),
		changes:    key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "send back")),
		yes:        key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "send, at the confirm")),
		editNote:   key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "edit a note")),
		removeNote: key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "remove a note")),
		noteAdd:    key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "add a note")),
		visual:     key.NewBinding(key.WithKeys("V"), key.WithHelp("V", "mark a range, then m")),
		noteNext:   key.NewBinding(key.WithKeys("]"), key.WithHelp("]n", "next note")),
		notePrev:   key.NewBinding(key.WithKeys("["), key.WithHelp("[n", "previous note")),
		newTask:    key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "new task")),
		newGoal:    key.NewBinding(key.WithKeys("G"), key.WithHelp("G", "new goal")),
		editTitle:  key.NewBinding(key.WithKeys("E"), key.WithHelp("E", "edit title")),
		cancel:     key.NewBinding(key.WithKeys("X"), key.WithHelp("X", "cancel")),
	}
}

func (k tuiKeys) nowHelp() [][]key.Binding {
	return [][]key.Binding{{k.up, k.down, k.docHalfUp, k.docHalfDn, k.open, k.filter}, {k.newTask, k.newGoal}, {k.toNow, k.toGoals, k.tab}, {k.refresh, k.redraw, k.help, k.quit}}
}

func (k tuiKeys) goalsHelp() [][]key.Binding {
	return [][]key.Binding{{k.up, k.down, k.open, k.toggle, k.filter}, {k.newTask, k.newGoal, k.editTitle, k.cancel}, {k.toNow, k.toGoals, k.tab}, {k.refresh, k.redraw, k.help, k.quit}}
}

func (k tuiKeys) goalHelp() [][]key.Binding {
	return [][]key.Binding{{k.up, k.down, k.open, k.toggle, k.docs, k.filter}, {k.newTask, k.newGoal, k.editTitle, k.cancel}, {k.noteAdd, k.editNote, k.removeNote, k.linkNext, k.pause}, {k.back, k.toGoals}, {k.refresh, k.redraw, k.help, k.quit}}
}

func (k tuiKeys) itemHelp() [][]key.Binding {
	return [][]key.Binding{{k.up, k.down, k.pageUp, k.pageDn, k.top, k.bottom}, {k.read, k.linkNext, k.copy, k.goal, k.editTitle, k.cancel, k.editNote, k.removeNote, k.back, k.toNow, k.toGoals}, {k.refresh, k.redraw, k.help, k.quit}}
}

func (k tuiKeys) answerHelp() []key.Binding {
	return []key.Binding{k.approve, k.changes, k.done, k.pause, k.editor, k.yes}
}

// docHelp is the Reader's keys, a pair on a line so the box fits a small screen.
func (k tuiKeys) docHelp() [][]key.Binding {
	help := func(keys, desc string) key.Binding { return key.NewBinding(key.WithHelp(keys, desc)) }
	return [][]key.Binding{
		{
			help("j k ↓ ↑", "move the cursor line"),
			help("ctrl+f ctrl+b", "page down, up (also space b pgdn pgup)"),
			help("ctrl+d ctrl+u", "half page down, up"),
			help("g G", "top, bottom (also home end)"),
			help("h l", "sideways (also ← →)"),
		},
		{help("/", "search; n N the next, previous match")},
		{
			help("m", "note on the cursor line, written in $EDITOR"),
			help("V", "mark a range, then m notes it"),
			help("]n [n", "next, previous note"),
			help("esc", "back; the notes are kept"),
		},
		{k.refresh, k.redraw, k.help, k.quit},
	}
}
