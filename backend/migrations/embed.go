// Package migrations SQL-миграции схемы для goose. Катит роль migrator, см. docs/adr/0004
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
