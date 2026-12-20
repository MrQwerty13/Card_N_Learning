// Package web embeds the frontend static files into the binary.
package web

import "embed"

//go:embed index.html style.css app.js
var FS embed.FS
