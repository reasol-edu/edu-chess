// Package web lleva la página dentro del programa.
package web

import "embed"

//go:embed index.html app.js accounts.js style.css
var Files embed.FS
