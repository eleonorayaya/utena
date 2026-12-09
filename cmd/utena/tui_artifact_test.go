package main

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
)

func artifactModel(t *testing.T, build func(gate, goal string) []api.Artifact, bodies map[string]string) (*tuiModel, *[]string) {
	t.Helper()
	f := &tuiFake{list: tuiFixture()}
	var reads []string
	var list []api.Artifact
	src := f.source()
	src.artifacts = func(_ context.Context, id string) ([]api.Artifact, error) {
		var out []api.Artifact
		for _, a := range list {
			if a.Item == id {
				out = append(out, a)
			}
		}
		return out, nil
	}
	src.readArtifact = func(_ context.Context, a api.Artifact) ([]byte, error) {
		reads = append(reads, artifactLabel(a))
		return []byte(bodies[artifactLabel(a)]), nil
	}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	m.src = src
	settle(m, press(m, "enter"))
	require.Equal(t, screenItem, m.screen)
	list = build(m.item.wait.id, m.item.wait.goal.ID)
	settle(m, press(m, "r"))
	return m, &reads
}

func TestTUIArtifact_TheItemListsItsAndItsGoalsArtifactsAndADigitOpensOne(t *testing.T) {
	t.Parallel()
	build := func(gate, goal string) []api.Artifact {
		return []api.Artifact{
			{Item: gate, Name: "plan.md", Version: 2, ContentType: "text/markdown", Size: 10, By: "ws.designer"},
			{Item: goal, Name: "run.log", Version: 1, ContentType: "text/plain", Size: 5, By: "owner"},
			{Item: goal, Name: "shot.png", Version: 1, ContentType: "image/png", Size: 900, By: "owner"},
		}
	}
	m, reads := artifactModel(t, build, map[string]string{"plan.md@2": "# The plan\n\nbody", "run.log@1": "a\tb\n# not a heading"})

	view := plain(m)
	assert.Contains(t, view, "1 plan.md")
	assert.NotContains(t, view, "plan.md@2", "no version beside a file name")
	assert.NotContains(t, view, "10 bytes", "no size for a markdown file")
	assert.Contains(t, view, "2 run.log · text/plain · 5 bytes")
	assert.Contains(t, view, "shot.png@1 --output FILE")

	settle(m, press(m, "1"))
	require.Equal(t, screenDoc, m.screen, plain(m))
	assert.Contains(t, plain(m), "The plan")
	assert.NotContains(t, plain(m), "# The plan", "markdown is rendered")

	settle(m, press(m, "esc"))
	settle(m, press(m, "2"))
	require.Equal(t, screenDoc, m.screen)
	assert.Contains(t, plain(m), "# not a heading", "plain text is shown as it is")

	settle(m, press(m, "esc"))
	settle(m, press(m, "3"))
	assert.Equal(t, screenItem, m.screen)
	assert.Equal(t, []string{"plan.md@2", "run.log@1"}, *reads)
}

func TestTUIArtifact_TooLargeIsRefusedWithoutAFetch(t *testing.T) {
	t.Parallel()
	build := func(gate, _ string) []api.Artifact {
		return []api.Artifact{{Item: gate, Name: "huge.md", Version: 1, ContentType: "text/markdown", Size: tuiDocLimit + 1}}
	}
	m, reads := artifactModel(t, build, nil)

	settle(m, press(m, "1"))

	assert.Equal(t, screenItem, m.screen)
	assert.Empty(t, *reads)
	assert.True(t, strings.Contains(m.docErr, "over the 1 MiB"), m.docErr)
}
