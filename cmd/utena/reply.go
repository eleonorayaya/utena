package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/eleonorayaya/utena/internal/rex"
)

const exitWorking = 6

var (
	errNoResumeRecord = errors.New("the pane has no Claude Code resume record")
	errNoTranscript   = errors.New("transcript not found")
	errNoProjects     = errors.New("find claude projects: no home directory")
)

type reply struct {
	Reply string `json:"reply"`
}

func (a *app) reply(ctx context.Context, args []string) int {
	var t rex.Target
	fs := a.flags("reply", &t)
	blockFlags(fs, &t)
	asJSON := fs.Bool("json", false, "print the reply as JSON")
	if code, ok := a.parse(fs, args); !ok {
		return code
	}
	if fs.NArg() > 0 {
		return a.usageError(fmt.Sprintf("unexpected argument %q", fs.Arg(0)))
	}
	pane, err := a.client.Pane(ctx, t)
	if err != nil {
		return a.fail(ctx, err)
	}
	t = paneTarget(t, pane)
	resume, err := a.client.ResumeRecords(ctx, t)
	if err != nil {
		return a.fail(ctx, err)
	}
	id, err := conversationID(resume)
	if err != nil {
		return a.replyError(ctx, err)
	}
	records, err := a.client.ProgramStatus(ctx, t)
	if err != nil {
		return a.fail(ctx, err)
	}
	text, err := a.lastReply(id)
	if err != nil {
		return a.replyError(ctx, err)
	}
	if *asJSON {
		err = a.printJSON(reply{Reply: text})
	} else {
		_, err = fmt.Fprintln(a.stdout, text)
	}
	if err != nil {
		return a.fail(ctx, fmt.Errorf("write reply: %w", err))
	}
	if root, ok := rootRecord(records); ok && root.State == activityWorking {
		a.printError("the agent is working, so its reply isn't final")
		return exitWorking
	}
	return exitOK
}

func (a *app) replyError(ctx context.Context, err error) int {
	if errors.Is(err, errNoResumeRecord) || errors.Is(err, errNoTranscript) {
		a.printError(err.Error())
		return exitNotFound
	}
	return a.fail(ctx, err)
}

func conversationID(records []rex.ResumeRecord) (string, error) {
	for _, r := range records {
		if !r.Chosen || r.Program != "claude" {
			continue
		}
		i := slices.Index(r.Command, "--resume")
		if i >= 0 && i+1 < len(r.Command) && r.Command[i+1] != "" {
			return r.Command[i+1], nil
		}
	}
	return "", errNoResumeRecord
}

func (a *app) lastReply(id string) (string, error) {
	if a.projects == nil {
		return "", errNoProjects
	}
	name, err := findTranscript(a.projects, id)
	if err != nil {
		return "", err
	}
	f, err := a.projects.Open(name)
	if err != nil {
		return "", fmt.Errorf("open transcript: %w", err)
	}
	defer func() { _ = f.Close() }()
	return readReply(f)
}

func findTranscript(projects fs.FS, id string) (string, error) {
	file := id + ".jsonl"
	if strings.ContainsAny(id, "/\\") || !fs.ValidPath(file) {
		return "", fmt.Errorf("conversation %q: %w", id, errNoTranscript)
	}
	dirs, err := fs.ReadDir(projects, ".")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("read claude projects: %w", err)
	}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		name := path.Join(d.Name(), file)
		info, err := fs.Stat(projects, name)
		if err == nil && info.Mode().IsRegular() {
			return name, nil
		}
	}
	return "", fmt.Errorf("conversation %s: %w", id, errNoTranscript)
}

type transcriptLine struct {
	Type        string `json:"type"`
	IsSidechain bool   `json:"isSidechain"`
	IsVirtual   bool   `json:"isVirtual"`
	Message     struct {
		ID      string `json:"id"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	} `json:"message"`
}

func readReply(r io.Reader) (string, error) {
	br := bufio.NewReader(r)
	var current string
	var texts []string
	var last string
	for {
		line, err := br.ReadBytes('\n')
		var l transcriptLine
		if json.Unmarshal(line, &l) == nil && l.Type == "assistant" && !l.IsSidechain && !l.IsVirtual {
			if l.Message.ID != current {
				current = l.Message.ID
				texts = nil
			}
			for _, c := range l.Message.Content {
				if c.Type == "text" {
					texts = append(texts, c.Text)
				}
			}
			if len(texts) > 0 {
				last = strings.Join(texts, "\n\n")
			}
		}
		if errors.Is(err, io.EOF) {
			return last, nil
		}
		if err != nil {
			return "", fmt.Errorf("read transcript: %w", err)
		}
	}
}
