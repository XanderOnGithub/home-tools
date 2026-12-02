//go:build !webembed

package chatweb

import "io/fs"

// Dist is nil: built without -tags webembed, so the server serves no UI.
var Dist fs.FS
