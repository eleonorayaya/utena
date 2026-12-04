package database_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

func TestDB_TranslatesUniqueAndForeignKeyErrors(t *testing.T) {
	t.Parallel()
	g := testsupport.NewMigratedDB(t).Gorm()
	host := &model.Host{Name: "h1", Endpoint: "e"}
	require.NoError(t, g.Create(host).Error)
	require.NoError(t, g.Create(&model.Workspace{Name: "w1", HostID: host.ID}).Error)

	t.Run("duplicate insert", func(t *testing.T) {
		err := g.Create(&model.Host{Name: "h1", Endpoint: "other"}).Error

		assert.ErrorIs(t, err, gorm.ErrDuplicatedKey)
	})
	t.Run("restricted delete", func(t *testing.T) {
		err := g.Where("id = ?", host.ID).Delete(&model.Host{}).Error

		assert.NotErrorIs(t, err, gorm.ErrForeignKeyViolated)
		assert.True(t, database.IsRestrictViolation(err))
	})
	t.Run("foreign key violation", func(t *testing.T) {
		err := g.Create(&model.Workspace{Name: "orphan", HostID: "nope"}).Error

		assert.ErrorIs(t, err, gorm.ErrForeignKeyViolated)
		assert.True(t, database.IsRestrictViolation(err))
	})
}
