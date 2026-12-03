//go:build !windows

package workspace

// claudeFullscreenExtra is what Claude's fullscreen renderer also gets
// (D148): nothing on macOS and Linux, where its panes are ptys.
var claudeFullscreenExtra [][2]string
