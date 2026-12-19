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

func TestAPI_ACreateWithAnIdSendsIt(t *testing.T) {
	t.Parallel()
	f := newFake(t, always(`{"id":"alpha-4"}`))

	out, err := f.run("w.a", "create", "--title=Goal", "-t", "epic", "--silent", "--id=alpha-4")

	require.NoError(t, err)
	assert.Equal(t, "alpha-4\n", out)
	assert.JSONEq(t, `{"id":"alpha-4","force_id_prefix":true,"title":"Goal","issue_type":"epic","priority":2,"actor":"w.a","metadata":{"creator":"w.a"}}`, one(t, f).Body)
}

func TestAPI_ACreateWithMetadataThatIsNotAnObjectIsRefused(t *testing.T) {
	t.Parallel()
	f := newFake(t, always(`{"id":"ut-7"}`))

	_, err := f.run("w.a", "create", "--title=Goal", "-t", "epic", "--metadata", "[1]")

	require.Error(t, err)
}

func TestAPI_ACreateCarriesTheDescriptionAndAcceptanceCriteria(t *testing.T) {
	t.Parallel()
	f := newFake(t, always(`{"id":"ut-7"}`))

	_, err := f.run("w.a", "create", "--title=T", "-t", "task", "--silent", "--description=a\nb", "--acceptance=- c")

	require.NoError(t, err)
	assert.JSONEq(t, `{"title":"T","issue_type":"task","priority":2,"actor":"w.a","metadata":{"creator":"w.a"},"description":"a\nb","acceptance_criteria":"- c"}`, one(t, f).Body)
}

func TestAPI_AnUpdateOfTheTextsIsOnePatchAndDoesNotMixWithAnotherChange(t *testing.T) {
	t.Parallel()
	f := newFake(t, always(`{}`))

	_, err := f.run("w.a", "update", "ut-1", "--acceptance=only this")
	require.NoError(t, err)
	req := one(t, f)
	assert.Equal(t, "PATCH", req.Method)
	assert.JSONEq(t, `{"actor":"w.a","patch":{"acceptance_criteria":"only this"}}`, req.Body)

	g := newFake(t, always(`{}`))
	_, err = g.run("w.a", "update", "ut-1", "--description=d", "--acceptance=a")
	require.NoError(t, err)
	assert.JSONEq(t, `{"actor":"w.a","patch":{"description":"d","acceptance_criteria":"a"}}`, one(t, g).Body)

	_, err = newFake(t, always(`{}`)).run("w.a", "update", "ut-1", "--description=d", "--title=x")
	require.Error(t, err)
}
