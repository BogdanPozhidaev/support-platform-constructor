package migrations

import "embed"

const CurrentVersion = 13

//go:embed *.sql
var Files embed.FS
