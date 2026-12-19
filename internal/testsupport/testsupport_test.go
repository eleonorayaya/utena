package testsupport_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

func TestParseTestDatabase_AcceptsSqliteAndPostgresOnly(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		value string
		want  database.Dialect
		ok    bool
	}{
		{"", "", false},
		{"oracle", "", false},
		{"SQLite", "", false},
		{"sqlite", database.SQLite, true},
		{"postgres", database.Postgres, true},
	} {
		got, err := testsupport.ParseTestDatabase(tt.value)
		if !tt.ok {
			require.Error(t, err, tt.value)
			assert.Contains(t, err.Error(), "run the tests with task test")
			continue
		}
		require.NoError(t, err, tt.value)
		assert.Equal(t, tt.want, got)
	}
}
