// Package tunnelvision carries the files that are installed on a server, so the
// apps always deploy exactly the version they were built from.
package tunnelvision

import (
	"embed"
	"strings"
)

// Server holds install.sh and everything it copies to the server.
//
//go:embed VERSION install.sh setup.sh compose.yaml compose.proxy.yaml Dockerfile caddy guard
var Server embed.FS

//go:embed VERSION
var version string

// Version is the release version, for example "1.2.3".
func Version() string { return strings.TrimSpace(version) }
