// Package migrations SQL-миграции схемы для goose. Катит роль migrator
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
