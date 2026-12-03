//go:build windows

package workspace

// claudeFullscreenExtra is what Claude's fullscreen renderer also gets on
// Windows (D148): the engine's panes are ConPTY's, which leaves stale
// fragments of Claude's incremental frames, so every frame is drawn whole.
var claudeFullscreenExtra = [][2]string{{"CLAUDE_CODE_ALT_SCREEN_FULL_REPAINT", "1"}}
