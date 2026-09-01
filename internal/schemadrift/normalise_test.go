package schemadrift

import "testing"

// TestNormalise pins the one rule that makes cross-schema comparison possible: a schema name is
// stripped where it qualifies an object, and nowhere else. It needs no database, because the whole
// question is string handling.
func TestNormalise(t *testing.T) {
	testCases := []struct {
		name       string
		input      string
		schemaName string
		want       string
	}{
		{
			name:       "quoted qualifier",
			input:      `CREATE INDEX i ON "tenant_abc-123".camera USING btree (p2p_id)`,
			schemaName: "tenant_abc-123",
			want:       `CREATE INDEX i ON <schema>.camera USING btree (p2p_id)`,
		},
		{
			name:       "bare qualifier",
			input:      "CREATE INDEX i ON base.tenant USING btree (deleted_at)",
			schemaName: "base",
			want:       "CREATE INDEX i ON <schema>.tenant USING btree (deleted_at)",
		},
		{
			name:       "qualifier inside a default expression",
			input:      `nextval('"tenant_abc-123".camera_id_seq'::regclass)`,
			schemaName: "tenant_abc-123",
			want:       `nextval('<schema>.camera_id_seq'::regclass)`,
		},
		{
			name:       "qualifier inside a foreign key reference",
			input:      "FOREIGN KEY (camera_id) REFERENCES base.camera(id) ON DELETE CASCADE",
			schemaName: "base",
			want:       "FOREIGN KEY (camera_id) REFERENCES <schema>.camera(id) ON DELETE CASCADE",
		},
		{
			// "database" contains "base". Without the trailing dot this became
			// data<schema>_settings, and because the two sides of a comparison use different
			// schema names, only one side was rewritten, so equal schemas reported drift.
			name:       "schema name embedded in an object name is left alone",
			input:      "CREATE INDEX i ON base.database_settings USING btree (id)",
			schemaName: "base",
			want:       "CREATE INDEX i ON <schema>.database_settings USING btree (id)",
		},
		{
			name:       "schema name absent",
			input:      "CREATE INDEX i ON camera USING btree (deleted_at)",
			schemaName: "base",
			want:       "CREATE INDEX i ON camera USING btree (deleted_at)",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := normalise(testCase.input, testCase.schemaName); got != testCase.want {
				t.Errorf("normalise(%q, %q)\n  got:  %q\n  want: %q",
					testCase.input, testCase.schemaName, got, testCase.want)
			}
		})
	}
}

// TestNormaliseMakesEquivalentSchemasComparable is the property the drift test depends on: the same
// definition read from two differently named schemas must normalise to the same string.
func TestNormaliseMakesEquivalentSchemasComparable(t *testing.T) {
	fromModels := normalise(`CREATE UNIQUE INDEX u ON "tenant_1111".camera USING btree (p2p_id) WHERE (deleted_at IS NULL)`, "tenant_1111")
	fromMigrations := normalise(`CREATE UNIQUE INDEX u ON "tenant_2222".camera USING btree (p2p_id) WHERE (deleted_at IS NULL)`, "tenant_2222")
	if fromModels != fromMigrations {
		t.Errorf("Equivalent definitions from different schemas did not normalise alike:\n  %q\n  %q", fromModels, fromMigrations)
	}
}
