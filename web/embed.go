// Package web — демо-интерфейс на UI-ките Альфа-Банка (core-components).
// Сборка: npm run build → dist, встраивается в бинарник api.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var files embed.FS

// FS — собранный интерфейс.
func FS() fs.FS {
	sub, err := fs.Sub(files, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}
