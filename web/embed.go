// Package web holds the front-end. The files are built into the server program,
// so the server is one file that needs nothing else to run.
package web

import "embed"

//go:embed index.html css js
var Files embed.FS
