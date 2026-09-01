// Package tenant carries the goose migrations for a tenant's own schema.
//
// The embed directive lives in this directory on purpose. goose's Provider scans the root of the
// filesystem it is given, so the .sql files have to sit at that root. Embedding from here makes the
// glob relative to this directory and roots them correctly; embedding from the parent package would
// nest them under "tenant/" and goose would report no migrations at all.
package tenant

import "embed"

//go:embed *.sql
var Migrations embed.FS
