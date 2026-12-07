package main

import (
	"context"
	"fmt"
	"io"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/api"
)

func markdownArtifact(a api.Artifact) bool {
	base, _, _ := strings.Cut(a.ContentType, ";")
	return strings.EqualFold(strings.TrimSpace(base), "text/markdown") || tuiIsMD(a.Name)
}

func renderFor(md string, width int, p palette, art *api.Artifact) ([]string, error) {
	if art == nil || markdownArtifact(*art) {
		return renderDoc(md, width, p)
	}
	return strings.Split(strings.TrimRight(md, "\n"), "\n"), nil
}

func artifactLabel(a api.Artifact) string {
	return fmt.Sprintf("%s@%d", a.Name, a.Version)
}

func artifactHidden(a api.Artifact) string {
	switch {
	case !textType(a.ContentType):
		return fmt.Sprintf("%s, %d bytes: save it with utena artifact get %s %s -o FILE", a.ContentType, a.Size, a.Item, artifactLabel(a))
	case a.Size > tuiDocLimit:
		return fmt.Sprintf("%d bytes, over the 1 MiB the viewer opens: save it with utena artifact get %s %s -o FILE", a.Size, a.Item, artifactLabel(a))
	}
	return ""
}

func (m *tuiModel) openArtifact(i int) tea.Cmd {
	if i < 0 || i >= len(m.item.artifacts) || m.src.readArtifact == nil {
		return nil
	}
	a := m.item.artifacts[i]
	if why := artifactHidden(a); why != "" {
		m.docErr = "Not shown here: " + why
		return nil
	}
	label := artifactLabel(a) + " by " + a.By
	return m.readDocCmd(label, &a, false)
}

func (m *tuiModel) artifactRows(p palette, w int) []string {
	var lines []string
	if m.item.artErr != "" {
		lines = append(lines, p.fg(p.muted).Render(tuiSafeText(m.item.artErr)))
	}
	for i, a := range m.item.artifacts {
		head := fmt.Sprintf("%s · %s · %d bytes", artifactLabel(a), a.ContentType, a.Size)
		if a.Item != m.item.wait.id {
			head += " · on " + a.Item
		}
		if i < 9 {
			head = fmt.Sprintf("%d ", i+1) + head
		}
		lines = append(lines, "▤ "+p.bold().Render(tuiSafeText(head)))
		note := artifactHidden(a)
		if note == "" && i < 9 {
			note = fmt.Sprintf("%d read it here", i+1)
		}
		for _, l := range tuiWrapWords(tuiSafeText(note), w) {
			lines = append(lines, p.fg(p.muted).Render(l))
		}
	}
	return lines
}

func readArtifactFrom(client *api.Client) func(ctx context.Context, a api.Artifact) ([]byte, error) {
	return func(ctx context.Context, a api.Artifact) ([]byte, error) {
		got, err := client.ReadArtifact(ctx, a.Item, a.Name, a.Version)
		if err != nil {
			return nil, err
		}
		defer func() { _ = got.Body.Close() }()
		return io.ReadAll(io.LimitReader(got.Body, tuiDocLimit+1))
	}
}
