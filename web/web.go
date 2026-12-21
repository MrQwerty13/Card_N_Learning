// Package web embeds the frontend static files into the binary.
package web

import "embed"

//go:embed index.html style.css app.js favicon.ico favicon.png apple-touch-icon.png CNL.jpg
var FS embed.FS
