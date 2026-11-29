package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
)

// UILogMax bounds ui.log: past it, its older half goes.
const UILogMax = 256 << 10

// UILog is where the failures of bindings', hooks' and menus' commands are
// kept (D124).
func UILog() string { return filepath.Join(paths.Home(), "logs", "ui.log") }

// reportUI reports a failed command a binding, hook or menu ran (D124): a
// line in ui.log, and a message on its client unless it already showed the
// user something.
func reportUI(args []string, stderr string) {
	msg := strings.TrimSpace(stderr)
	msg = strings.TrimPrefix(msg, "imux: ")
	if i := strings.IndexByte(msg, '\n'); i >= 0 {
		msg = msg[:i]
	}
	if msg == "" {
		msg = "failed"
	}
	cmd := uiName(args)
	appendUILog(fmt.Sprintf("%s imux %s: %s\n", time.Now().Format(time.RFC3339), strings.Join(args, " "), msg))
	if engine.Said() {
		return
	}
	c := engine.Cmd{"display-message", "-d", "6000"}
	if client := flagValue(args, "--client"); client != "" {
		c = append(c, "-c", client)
	}
	text := i18n.T("ui.failed", cmd, msg)
	if r := []rune(text); len(r) > 200 {
		text = string(r[:200]) + "…"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = engine.New(paths.EngineConf()).Run(ctx, append(c, engine.EscapeFormat(text)))
}

// uiName is the command's name as the user knows it: hidden commands'
// leading underscores off.
func uiName(args []string) string {
	if len(args) == 0 {
		return "imux"
	}
	n := strings.TrimLeft(args[0], "_")
	if len(args) > 1 && !strings.HasPrefix(args[1], "-") && len(args[1]) < 24 {
		n += " " + args[1]
	}
	return n
}

// flagValue is the value after flag in args ("" without one).
func flagValue(args []string, flag string) string {
	for i, a := range args {
		if a == flag && i+1 < len(args) {
			return args[i+1]
		}
		if v, ok := strings.CutPrefix(a, flag+"="); ok {
			return v
		}
	}
	return ""
}

// appendUILog adds line to ui.log, keeping it under UILogMax.
func appendUILog(line string) {
	p := UILog()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return
	}
	if fi, err := os.Stat(p); err == nil && fi.Size() > UILogMax {
		if b, err := os.ReadFile(p); err == nil {
			b = b[len(b)/2:]
			if i := strings.IndexByte(string(b), '\n'); i >= 0 {
				b = b[i+1:]
			}
			_ = os.WriteFile(p, b, 0o600)
		}
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(line)
}

// LastUIFailures is ui.log's last n lines, newest last.
func LastUIFailures(n int) []string {
	b, err := os.ReadFile(UILog())
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	if len(lines) == 1 && lines[0] == "" {
		return nil
	}
	return lines
}
