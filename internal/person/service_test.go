package person_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/person"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

func TestService_SeenRecordsAtOnceThenAtMostOncePerHour(t *testing.T) {
	t.Parallel()
	db := testsupport.NewMigratedDB(t)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	svc := person.NewService(person.NewStore(db), func() time.Time { return now })
	ctx := context.Background()
	lastSeen := func() time.Time {
		var p model.Person
		require.NoError(t, db.Gorm().Where("name = ?", "ann").Take(&p).Error)
		return p.LastSeen
	}

	known, err := svc.Known(ctx, "ann")
	require.NoError(t, err)
	assert.False(t, known)

	require.NoError(t, svc.Seen(ctx, "ann", ""))
	known, err = svc.Known(ctx, "ann")
	require.NoError(t, err)
	assert.True(t, known, "the first sight is written at once")
	first := lastSeen()

	now = now.Add(59 * time.Minute)
	require.NoError(t, svc.Seen(ctx, "ann", ""))
	assert.True(t, lastSeen().Equal(first), "no second write inside the hour")

	now = now.Add(2 * time.Minute)
	require.NoError(t, svc.Seen(ctx, "ann", ""))
	assert.True(t, lastSeen().After(first), "written again after the hour")
}

func TestService_ASubjectGivesTheNameAndAnEmptyOneNeverErasesIt(t *testing.T) {
	t.Parallel()
	db := testsupport.NewMigratedDB(t)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	svc := person.NewService(person.NewStore(db), func() time.Time { return now })
	ctx := context.Background()
	uuid := "3f2504e0-4f89-41d3-9a0c-0305e82c3301"

	require.NoError(t, svc.Seen(ctx, "ann", uuid))
	now = now.Add(2 * time.Hour)
	require.NoError(t, svc.Seen(ctx, "ann", ""))

	name, err := svc.NameOf(ctx, uuid)
	require.NoError(t, err)
	assert.Equal(t, "ann", name)
	name, err = svc.NameOf(ctx, "other")
	require.NoError(t, err)
	assert.Empty(t, name)
}

func TestStore_Service_TwoPeopleWithOneSubjectReadAsTheNewest(t *testing.T) {
	t.Parallel()
	db := testsupport.NewMigratedDB(t)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	svc := person.NewService(person.NewStore(db), func() time.Time { return now })
	ctx := context.Background()
	uuid := "3f2504e0-4f89-41d3-9a0c-0305e82c3301"

	require.NoError(t, svc.Seen(ctx, "ann", uuid))
	now = now.Add(time.Minute)
	require.NoError(t, svc.Seen(ctx, "anna", uuid))

	name, err := svc.NameOf(ctx, uuid)
	require.NoError(t, err)
	assert.Equal(t, "anna", name)
}
