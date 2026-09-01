package storage

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestIsPgErrorCode(t *testing.T) {
	duplicateSchemaErr := &pgconn.PgError{Code: pgCodeDuplicateSchema}

	tests := []struct {
		testName string
		err      error
		codes    []string
		want     bool
	}{
		{
			// The case that matters in practice: errors reach us wrapped, through GORM.
			"wrapped match",
			fmt.Errorf("failed to orphan schema: %w", duplicateSchemaErr),
			[]string{pgCodeDuplicateSchema},
			true,
		},
		{"bare match", duplicateSchemaErr, []string{pgCodeDuplicateSchema}, true},
		{"match among several codes", duplicateSchemaErr, []string{pgCodeInvalidSchemaName, pgCodeDuplicateSchema}, true},
		{"different code", duplicateSchemaErr, []string{pgCodeInvalidSchemaName}, false},
		{"no codes given", duplicateSchemaErr, nil, false},
		{"not a postgres error", errors.New("some other failure"), []string{pgCodeDuplicateSchema}, false},
		{"nil error", nil, []string{pgCodeDuplicateSchema}, false},
	}

	for _, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			if got := isPgErrorCode(tc.err, tc.codes...); got != tc.want {
				t.Errorf("Expected isPgErrorCode to return %v, got %v", tc.want, got)
			}
		})
	}
}
