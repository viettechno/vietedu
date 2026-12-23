// Package migrations embeds the SQL migrations into the server binary.
package migrations

import "embed"

// FS holds every golang-migrate file of this directory.
//
//go:embed *.sql
var FS embed.FS
