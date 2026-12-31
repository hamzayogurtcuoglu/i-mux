//go:build unix

package sysx

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"
)

// The signals imux's processes send each other and quit on.
var (
	SIGUSR1  os.Signal = syscall.SIGUSR1
	SIGWINCH os.Signal = syscall.SIGWINCH
	SIGTERM  os.Signal = syscall.SIGTERM
	SIGHUP   os.Signal = syscall.SIGHUP
	SIGINT   os.Signal = syscall.SIGINT
)

// Notify is signal.Notify.
func Notify(c chan<- os.Signal, sig ...os.Signal) { signal.Notify(c, sig...) }

// Stop is signal.Stop.
func Stop(c chan<- os.Signal) { signal.Stop(c) }

// Signal sends sig to the process pid.
func Signal(pid int, sig os.Signal) error {
	s, ok := sig.(syscall.Signal)
	if !ok {
		return errors.New("sysx: not a signal")
	}
	return syscall.Kill(pid, s)
}

// Alive reports whether the process pid exists.
func Alive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// Lock takes an exclusive flock on f, waiting for it when wait is set. It
// returns false (and no error) when wait is off and another holds it. The
// lock keeps no one from reading or writing the file.
func Lock(f *os.File, wait bool) (bool, error) {
	how := syscall.LOCK_EX
	if !wait {
		how |= syscall.LOCK_NB
	}
	for {
		err := syscall.Flock(int(f.Fd()), how)
		switch {
		case err == nil:
			return true, nil
		case errors.Is(err, syscall.EINTR):
			continue
		case errors.Is(err, syscall.EWOULDBLOCK):
			return false, nil
		default:
			return false, err
		}
	}
}

// Unlock releases Lock's lock.
func Unlock(f *os.File) error { return syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }

// Exec replaces the process with path (argv, env). It returns only on failure.
func Exec(path string, argv, env []string) error { return syscall.Exec(path, argv, env) }

// KillGroupOnCancel puts cmd in a process group of its own and makes its
// context's cancel kill the whole group: children it started go too, and
// pipes they hold do not keep the caller waiting. Process attributes cmd
// has already stay.
func KillGroupOnCancel(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}

// KillTreeOnCancel makes cmd's context's cancel end it with every process it
// started (D249): KillGroupOnCancel here.
func KillTreeOnCancel(cmd *exec.Cmd) { KillGroupOnCancel(cmd) }

// EndOnCancel makes cmd's context's cancel ask it to end (SIGTERM) in place
// of killing it (D250): git then takes its lock files away. It stays in the
// caller's process group, where it may ask at the terminal; set WaitDelay,
// after which it is killed.
func EndOnCancel(cmd *exec.Cmd) {
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
}

// EndTreeOnCancel is EndOnCancel for cmd with everything it started, in a
// process group of its own; what is left of it after grace is killed.
func EndTreeOnCancel(cmd *exec.Cmd, grace time.Duration) {
	KillGroupOnCancel(cmd)
	cmd.Cancel = func() error {
		pid := cmd.Process.Pid
		time.AfterFunc(grace, func() { _ = KillGroup(pid) })
		return TermGroup(pid)
	}
}

// TermGroup asks the process group pgid (a KillGroupOnCancel command's pid)
// to end: SIGTERM.
func TermGroup(pgid int) error { return syscall.Kill(-pgid, syscall.SIGTERM) }

// KillGroup ends the process group pgid at once: SIGKILL.
func KillGroup(pgid int) error { return syscall.Kill(-pgid, syscall.SIGKILL) }

// StartDetached starts the command newCmd makes in a session of its own (no
// controlling terminal) and does not wait for it.
func StartDetached(newCmd func() *exec.Cmd) error {
	cmd, err := StartDetachedCmd(newCmd)
	if err != nil {
		return err
	}
	return cmd.Process.Release()
}

// StartDetachedCmd starts the command newCmd makes in a session of its own
// and returns it started, for the caller to wait for or leave.
func StartDetachedCmd(newCmd func() *exec.Cmd) (*exec.Cmd, error) {
	cmd := newCmd()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}

// HomeEnv is the variable that names the user's home folder.
const HomeEnv = "HOME"

// PathKey is path p as the file system tells paths apart, for keys and
// hashes: p itself.
func PathKey(p string) string { return p }

// PermBits reports whether a file's group and other permission bits mean
// something, so imux sets them (0600 files, 0700 folders) and checks them.
const PermBits = true

// ExeSuffix ends an executable's file name.
const ExeSuffix = ""

// POSIXShell reports whether a POSIX sh runs the command lines i-mux gives
// its engine (§9.2a).
const POSIXShell = true

// ShellArgv is how the user's interactive shell sh (the engine's default-shell)
// starts in a pane: as a login shell.
func ShellArgv(sh string) []string { return []string{sh, "-l"} }

// Command is how the program at path runs with args, with no shell between:
// argv[0] is what is run. On Unix, path itself.
func Command(path string, args ...string) []string { return append([]string{path}, args...) }

// InstallShell is how an install or fix command line runs: sh -c.
func InstallShell(cmd string) []string { return []string{"sh", "-c", cmd} }

// UserShell is how a command line the user wrote for an agent (Claude's
// status line) runs, as the agent runs it: sh -c.
func UserShell(cmd string) []string { return []string{"sh", "-c", cmd} }

// ShortPath is p in a form with no spaces where the system has one; p.
func ShortPath(p string) string { return p }

// Executable reports whether a regular file's mode lets it run.
func Executable(fi os.FileInfo) bool { return fi.Mode().Perm()&0o111 != 0 }

// CrossDevice reports whether err is a rename across file systems.
func CrossDevice(err error) bool { return errors.Is(err, syscall.EXDEV) }

// Rename is os.Rename: on Unix a file open elsewhere never stops it.
func Rename(oldpath, newpath string) error { return os.Rename(oldpath, newpath) }

// Remove is os.Remove: on Unix a file open elsewhere never stops it.
func Remove(path string) error { return os.Remove(path) }

// ConsoleFont is the font of the Windows console window this process draws
// in; on Unix there is none ("", false): the terminal's font is its own.
func ConsoleFont() (string, bool) { return "", false }

// SetConsoleFont switches the console window's font; on Unix it does
// nothing.
func SetConsoleFont(string) bool { return false }

// OpenTerminal opens the process's terminal for a dialog of its own when
// its input and output are pipes (imux choose in a plugin's popup, D190):
// /dev/tty, to read and to write.
func OpenTerminal() (in, out *os.File, err error) {
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, nil, err
	}
	return f, f, nil
}
