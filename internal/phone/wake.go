package phone

// A change of the devices wakes the Remote server's streams at once (D164,
// D180): one removed, locked or made read only. In this process, the servers
// that serve the store's folder are woken directly; in another process (imux
// phone forget, the Remote dialog), the running server is woken through its
// wake (sysx.Wake: SIGUSR1, or its named event on Windows), and only while it
// holds server.lock: a pid in server.json alone may be another program's by
// now, and SIGUSR1 ends a program that does not expect it.

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
)

// storeServers are this process's servers, by their store's folder.
var storeServers = struct {
	sync.Mutex
	m map[string]map[*Server]bool
}{m: map[string]map[*Server]bool{}}

func storeKey(st *Store) string { return sysx.PathKey(filepath.Clean(st.Dir)) }

// watchStore has s woken when st's devices change in this process, until s
// stops.
func watchStore(st *Store, s *Server) {
	if st == nil {
		return
	}
	k := storeKey(st)
	storeServers.Lock()
	if storeServers.m[k] == nil {
		storeServers.m[k] = map[*Server]bool{}
	}
	storeServers.m[k][s] = true
	storeServers.Unlock()
	go func() {
		<-s.Done
		storeServers.Lock()
		delete(storeServers.m[k], s)
		if len(storeServers.m[k]) == 0 {
			delete(storeServers.m, k)
		}
		storeServers.Unlock()
	}()
}

// changed wakes the streams of the store's server: its devices changed.
func (s *Store) changed() {
	storeServers.Lock()
	var here []*Server
	for srv := range storeServers.m[storeKey(s)] {
		here = append(here, srv)
	}
	storeServers.Unlock()
	for _, srv := range here {
		srv.wakeAll()
	}
	if pid := s.serverPID(); pid > 0 && pid != os.Getpid() {
		_ = sysx.Wake(pid)
	}
}

// serverPID is the running server's pid while it holds server.lock; 0 when
// none does.
func (s *Store) serverPID() int {
	f, err := os.OpenFile(s.file("server.lock"), os.O_RDWR, paths.FileMode)
	if err != nil {
		return 0
	}
	defer f.Close()
	got, err := sysx.Lock(f, false)
	if err != nil {
		return 0
	}
	if got {
		_ = sysx.Unlock(f) // free: no server holds it
		return 0
	}
	var i Info
	if s.read("server.json", &i) != nil {
		return 0
	}
	return i.PID
}

// holdServerLock takes server.lock for the running server, once it listens
// for its wake and server.json has its pid; closing the file lets go. Another
// process's serverPID holds it a moment while it looks: that is waited out,
// for at most a tenth of a second.
func (s *Store) holdServerLock() (*os.File, error) {
	if err := paths.EnsureDir(s.Dir); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(s.file("server.lock"), os.O_RDWR|os.O_CREATE, paths.FileMode)
	if err != nil {
		return nil, err
	}
	for try := 1; ; try++ {
		got, err := sysx.Lock(f, false)
		if err == nil && got {
			return f, nil
		}
		if err == nil && try < 20 {
			time.Sleep(5 * time.Millisecond)
			continue
		}
		if err == nil {
			err = errors.New("phone: another server holds server.lock")
		}
		f.Close()
		return nil, err
	}
}
