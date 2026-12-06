//go:build windows

package testutil

// engineSocketDir: on Windows the engine listens on a named pipe, which ends
// with its server; no socket file is left (D177).
func engineSocketDir() string { return "" }

func removeSocket(string, string) {}

func socketAnswers(string) bool { return false }
