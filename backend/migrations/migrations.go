// Package migrations embebe los archivos SQL de golang-migrate en el binario.
//
// Convención de nombres: NNNNNN_descripcion.up.sql y NNNNNN_descripcion.down.sql
// (crear con `make migrate-new name=descripcion`). Una migración ya aplicada en
// algún entorno nunca se edita: se agrega otra nueva que corrija.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
