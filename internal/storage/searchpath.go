package storage

import (
	"fmt"

	"github.com/lib/pq"
)

// Should only be used inside a transaction
func setLocalSearchPath(db SQLExecutor, schemaName string) error {
	return db.Exec(fmt.Sprintf(`SET LOCAL search_path TO %s`, pq.QuoteIdentifier(schemaName))).Error
}
