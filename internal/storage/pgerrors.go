package storage

import (
	"errors"
	"slices"

	"github.com/jackc/pgx/v5/pgconn"
)

// PostgreSQL SQLSTATE codes we act on rather than merely report.
// See https://www.postgresql.org/docs/current/errcodes-appendix.html
const (
	pgCodeDuplicateSchema   = "42P06"
	pgCodeInvalidSchemaName = "3F000"
	pgCodeUniqueViolation   = "23505"
)

// isPgErrorCode reports whether err is a PostgreSQL server error carrying one of the given codes.
// The error raised by a single DDL statement is authoritative in a way a preceding existence check
// is not, so callers can branch on it without opening a check-then-act race.
func isPgErrorCode(err error, codes ...string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	return slices.Contains(codes, pgErr.Code)
}
