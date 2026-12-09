package bd_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAPI_ACreateWithMetadataKeepsItsKeysBesideTheCreator(t *testing.T) {
	t.Parallel()
	f := newFake(t, always(`{"id":"ut-7"}`))

	out, err := f.run("w.a", "create", "--title=Goal", "-t", "epic", "-l", "project:demo", "--silent", "--metadata", `{"links":["https://a.example/1"],"creator":"someone else"}`)

	require.NoError(t, err)
	assert.Equal(t, "ut-7\n", out)
	req := one(t, f)
	assert.JSONEq(t, `{"title":"Goal","issue_type":"epic","priority":2,"actor":"w.a","labels":["project:demo"],"metadata":{"links":["https://a.example/1"],"creator":"w.a"}}`, req.Body)
}

func TestAPI_ACreateWithMetadataThatIsNotAnObjectIsRefused(t *testing.T) {
	t.Parallel()
	f := newFake(t, always(`{"id":"ut-7"}`))

	_, err := f.run("w.a", "create", "--title=Goal", "-t", "epic", "--metadata", "[1]")

	require.Error(t, err)
}
