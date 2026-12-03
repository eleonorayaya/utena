package database

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

const sqlStateRestrictViolation = "23001"

func IsDuplicate(err error) bool { return errors.Is(err, gorm.ErrDuplicatedKey) }

const sqliteConstraintTrigger = 1811

func IsRestrictViolation(err error) bool {
	if errors.Is(err, gorm.ErrForeignKeyViolated) {
		return true
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == sqlStateRestrictViolation
	}
	var coded interface{ Code() int }
	return errors.As(err, &coded) && coded.Code() == sqliteConstraintTrigger
}
