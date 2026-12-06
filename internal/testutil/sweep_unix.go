//go:build !windows

package testutil

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// engineSocketDir is the folder the engine keeps its sockets in, as it
// finds it: $TMUX_TMPDIR (or /tmp), resolved, then imux-core-<uid>.
func engineSocketDir() string {
	tmp := os.Getenv("TMUX_TMPDIR")
	if tmp == "" {
		tmp = "/tmp"
	}
	if r, err := filepath.EvalSymlinks(tmp); err == nil {
		tmp = r
	}
	return filepath.Join(tmp, "imux-core-"+strconv.Itoa(os.Getuid()))
}

// socketAnswers reports a server listening on the socket at p.
func socketAnswers(p string) bool {
	c, err := net.DialTimeout("unix", p, 200*time.Millisecond)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

// removeSocket removes the socket dir/name once nothing answers on it: a
// server that did not stop (one kill-server could not reach) keeps the
// file it is reached by.
func removeSocket(dir, name string) {
	p := filepath.Join(dir, name)
	fi, err := os.Lstat(p)
	if err != nil || fi.Mode()&os.ModeSocket == 0 {
		return
	}
	for deadline := time.Now().Add(3 * time.Second); socketAnswers(p); {
		if time.Now().After(deadline) {
			return // still served
		}
		time.Sleep(50 * time.Millisecond)
	}
	_ = os.Remove(p)
}
