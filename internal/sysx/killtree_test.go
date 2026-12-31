package sysx_test

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/sysx"
)

const starterEnv = "IMUX_TEST_STARTER"

// TestStarterHelper is no test: it is the starter of TestKillTreeOnCancel,
// which, as Git for Windows' git.exe does, starts the program that does the
// work and waits for it.
func TestStarterHelper(t *testing.T) {
	switch os.Getenv(starterEnv) {
	case "starter":
		cmd := exec.Command(os.Args[0], "-test.run", "^TestStarterHelper$")
		cmd.Env = append(os.Environ(), starterEnv+"=worker")
		cmd.Stdout = os.Stdout
		_ = cmd.Run()
	case "worker":
		_, _ = os.Stdout.WriteString("worker " + strconv.Itoa(os.Getpid()) + "\n")
		time.Sleep(time.Minute)
	}
}

// TestKillTreeOnCancel (T223.1, D249; T224.1, D250): a command ended by its
// context leaves nothing it started behind.
func TestKillTreeOnCancel(t *testing.T) {
	t.Run("kill", func(t *testing.T) { endsWhole(t, sysx.KillTreeOnCancel) })
	t.Run("end", func(t *testing.T) {
		endsWhole(t, func(cmd *exec.Cmd) { sysx.EndTreeOnCancel(cmd, 200*time.Millisecond) })
	})
}

func endsWhole(t *testing.T, onCancel func(*exec.Cmd)) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run", "^TestStarterHelper$")
	cmd.Env = append(os.Environ(), starterEnv+"=starter")
	onCancel(cmd)
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	line, _ := bufio.NewReader(out).ReadString('\n')
	pid, err := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(line), "worker "))
	if err != nil {
		t.Fatalf("the worker said %q", line)
	}
	if !sysx.Alive(pid) {
		t.Fatal("the worker does not run")
	}
	cancel()
	_ = cmd.Wait()
	for end := time.Now().Add(10 * time.Second); sysx.Alive(pid); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the worker went on after its starter was ended")
		}
	}
}
