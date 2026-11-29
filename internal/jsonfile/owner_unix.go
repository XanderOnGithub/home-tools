//go:build unix

package jsonfile

import (
	"os"
	"path/filepath"
	"syscall"
)

// keepOwner gives f the owner of the file at path, if it exists, else
// of the folder it goes in, so replacing or adding another program's file
// (a game's whitelist, a plugin) doesn't take it away from that program.
// Best effort: only root may change owners, and a file we already own
// needs nothing.
func keepOwner(f *os.File, path string) {
	info, err := os.Stat(path)
	if err != nil {
		if info, err = os.Stat(filepath.Dir(path)); err != nil {
			return
		}
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(st.Uid) == os.Getuid() && int(st.Gid) == os.Getgid() {
		return
	}
	// Not root: EPERM. Nothing more to do; the write itself still succeeds.
	_ = f.Chown(int(st.Uid), int(st.Gid))
}
