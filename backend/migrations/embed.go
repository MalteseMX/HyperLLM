package migrations

import "embed"

// FS embeds all goose SQL migration scripts under backend/migrations.
//
//go:embed *.sql
var FS embed.FS
