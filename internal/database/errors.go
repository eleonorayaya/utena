package database

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

const sqlStateRestrictViolation = "23001"

func IsDuplicate(err error) bool { return errors.Is(err, gorm.ErrDuplicatedKey) }

func IsRestrictViolation(err error) bool {
	if errors.Is(err, gorm.ErrForeignKeyViolated) {
		return true
	}
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == sqlStateRestrictViolation
}
