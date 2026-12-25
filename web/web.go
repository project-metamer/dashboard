// Package web holds the pages shown in the window and in the browser.
package web

import "embed"

//go:embed index.html app.js shared.js public style.css icon.svg fonts
var Files embed.FS
