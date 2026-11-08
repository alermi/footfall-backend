// Package schemadrift compares two Postgres schemas that are meant to be identical.
//
// It exists because this project describes its schema twice: as GORM models in internal/models, and
// as goose migrations in internal/migrator. Only the migrations author production schema, so drift
// between the two cannot leave tenants on different schemas; what it can do is leave the structs
// querying columns that no longer exist. Comparing a schema built each way turns that into a test
// failure that names the offending column, index or constraint.
package schemadrift

import (
	"fmt"
	"sort"
	"strings"

	"github.com/alermi/footfall-backend/internal/storage"
)

// schemaPlaceholder stands in for the schema's own name. Postgres renders that name inside index
// definitions, foreign key references and nextval() defaults, so two scratch schemas would
// otherwise differ on nearly every line for no meaningful reason.
const schemaPlaceholder = "<schema>"

// gooseVersionTable is created by goose inside whatever schema it migrates. The models side has no
// counterpart, so leaving it in would fail every comparison for a reason unrelated to drift.
const gooseVersionTable = "goose_db_version"

// Snapshot is a normalised, order independent description of one schema.
type Snapshot struct {
	SchemaName string
	Tables     []string
	lines      []string
}

// Lines returns the canonical rendering: one sorted line per table, column, index and constraint.
func (s Snapshot) Lines() []string { return s.lines }

type columnRow struct {
	TableName     string
	ColumnName    string
	DataType      string
	IsNullable    string
	ColumnDefault string
}

type definitionRow struct {
	TableName string
	Name      string
	Def       string
}

// Take reads a schema back out of Postgres. It deliberately asks Postgres to render index and
// constraint definitions itself, via pg_get_indexdef and pg_get_constraintdef, so that details this
// code would otherwise have to reconstruct by hand come back canonical: partial index predicates,
// ON DELETE actions, CHECK expressions.
func Take(db storage.BaseDB, schemaName string) (Snapshot, error) {
	if schemaName == "" {
		return Snapshot{}, fmt.Errorf("schemaName is empty")
	}

	// Tables and columns are both discovered from pg_class with the same relkind filter, so the two
	// cannot disagree about what counts as a table. Reading tables from information_schema instead
	// would: it reports a partitioned parent as a BASE TABLE, while relkind 'r' alone excludes it,
	// which would list the parent with no columns at all and hide any column drift on it.
	var tables []string
	if err := db.Raw(
		`SELECT cls.relname AS table_name
		 FROM pg_class cls
		 JOIN pg_namespace nsp ON nsp.oid = cls.relnamespace
		 WHERE nsp.nspname = ? AND cls.relkind IN ('r', 'p') AND cls.relname <> ?`,
		schemaName, gooseVersionTable,
	).Scan(&tables).Error; err != nil {
		return Snapshot{}, fmt.Errorf("could not list the tables in %q: %w", schemaName, err)
	}

	// Columns come from pg_catalog rather than information_schema.columns, because that view's
	// data_type drops type modifiers: varchar(32) and varchar(255) both read as "character
	// varying", numeric(10,2) as "numeric", and every array as "ARRAY", so integer[] and text[]
	// would compare equal. format_type renders the type as declared, modifiers included.
	var columns []columnRow
	if err := db.Raw(
		`SELECT cls.relname AS table_name,
		        att.attname AS column_name,
		        format_type(att.atttypid, att.atttypmod) AS data_type,
		        CASE WHEN att.attnotnull THEN 'NO' ELSE 'YES' END AS is_nullable,
		        COALESCE(pg_get_expr(def.adbin, def.adrelid), '') AS column_default
		 FROM pg_attribute att
		 JOIN pg_class cls ON cls.oid = att.attrelid
		 JOIN pg_namespace nsp ON nsp.oid = cls.relnamespace
		 LEFT JOIN pg_attrdef def ON def.adrelid = att.attrelid AND def.adnum = att.attnum
		 WHERE nsp.nspname = ? AND cls.relkind IN ('r', 'p') AND cls.relname <> ?
		   AND att.attnum > 0 AND NOT att.attisdropped`,
		schemaName, gooseVersionTable,
	).Scan(&columns).Error; err != nil {
		return Snapshot{}, fmt.Errorf("could not list the columns in %q: %w", schemaName, err)
	}

	var indexes []definitionRow
	if err := db.Raw(
		`SELECT tablename AS table_name, indexname AS name, indexdef AS def
		 FROM pg_indexes
		 WHERE schemaname = ? AND tablename <> ?`,
		schemaName, gooseVersionTable,
	).Scan(&indexes).Error; err != nil {
		return Snapshot{}, fmt.Errorf("could not list the indexes in %q: %w", schemaName, err)
	}

	var constraints []definitionRow
	if err := db.Raw(
		`SELECT rel.relname AS table_name, con.conname AS name,
		        pg_get_constraintdef(con.oid) AS def
		 FROM pg_constraint con
		 JOIN pg_class rel ON rel.oid = con.conrelid
		 JOIN pg_namespace nsp ON nsp.oid = con.connamespace
		 WHERE nsp.nspname = ? AND rel.relname <> ?`,
		schemaName, gooseVersionTable,
	).Scan(&constraints).Error; err != nil {
		return Snapshot{}, fmt.Errorf("could not list the constraints in %q: %w", schemaName, err)
	}

	lines := make([]string, 0, len(tables)+len(columns)+len(indexes)+len(constraints))
	for _, table := range tables {
		lines = append(lines, "table      "+table)
	}
	for _, c := range columns {
		lines = append(lines, fmt.Sprintf("column     %s.%s type=%s nullable=%s default=%s",
			c.TableName, c.ColumnName, c.DataType, c.IsNullable,
			normalise(c.ColumnDefault, schemaName)))
	}
	for _, i := range indexes {
		lines = append(lines, fmt.Sprintf("index      %s %s", i.Name, normalise(i.Def, schemaName)))
	}
	for _, c := range constraints {
		lines = append(lines, fmt.Sprintf("constraint %s.%s %s",
			c.TableName, c.Name, normalise(c.Def, schemaName)))
	}
	sort.Strings(lines)

	return Snapshot{SchemaName: schemaName, Tables: tables, lines: lines}, nil
}

// normalise strips the schema's own name where it appears as a qualifier.
//
// Both forms are anchored on the trailing dot, because Postgres only ever renders a schema name as
// a qualifier: "ON base.tenant", "nextval('base.tenant_id_seq'::regclass)". Matching the bare name
// anywhere would also rewrite object names that merely contain it, so a schema called "base" would
// turn database_settings into data<schema>_settings and report drift that is not there.
//
// The quoted form is replaced first: a name containing dashes, such as tenant_<uuid>, is always
// rendered quoted, and replacing the bare form first would leave a stray pair of quotes behind.
func normalise(s, schemaName string) string {
	s = strings.ReplaceAll(s, `"`+schemaName+`".`, schemaPlaceholder+".")
	return strings.ReplaceAll(s, schemaName+".", schemaPlaceholder+".")
}

// Diff reports the lines present on one side only, labelled by which side they came from. An empty
// result means the two schemas are equivalent.
func Diff(fromModels, fromMigrations Snapshot) []string {
	inModels := toSet(fromModels.lines)
	inMigrations := toSet(fromMigrations.lines)

	diffs := make([]string, 0)
	for _, line := range fromModels.lines {
		if !inMigrations[line] {
			diffs = append(diffs, "only in models:     "+line)
		}
	}
	for _, line := range fromMigrations.lines {
		if !inModels[line] {
			diffs = append(diffs, "only in migrations: "+line)
		}
	}
	return diffs
}

func toSet(lines []string) map[string]bool {
	set := make(map[string]bool, len(lines))
	for _, line := range lines {
		set[line] = true
	}
	return set
}
