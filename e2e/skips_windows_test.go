//go:build e2e && windows

package e2e

// windowsSkips are the e2e tests that cannot apply on Windows (T90.9), each
// with its reason; every other test runs there on i-mux-core.
var windowsSkips = map[string]string{
	// install.sh is the installer of macOS and Linux; install.ps1 has its own test
	// (internal/update, TestInstallPS1Windows) and CI's windows-installer job.
	"TestInstallScript":             "install.sh (macOS and Linux)",
	"TestInstallScriptBringsEngine": "install.sh (macOS and Linux)",
	"TestInstallScriptOldSessions":  "install.sh (macOS and Linux)",
	"TestInstallScriptOffersFont":   "install.sh (macOS and Linux)",
	"TestInstallScriptReplacesBoth": "install.sh (macOS and Linux)",

	// They find i-mux's processes by command line with pgrep or ps.
	"TestWatcherLifecycle":      "pgrep finds the watcher by its command line",
	"TestSidebarRevivesWatcher": "pgrep finds the watcher by its command line",
	"TestNoResidentProcesses":   "ps lists the processes' command lines",

	// Their fakes are sh scripts that Windows cannot run as programs.
	"TestExplorerHover":           "the fake editor is an sh script",
	"TestExplorerMenus":           "the fake editor is an sh script",
	"TestExplorerAndSearch":       "the fake editor is an sh script",
	"TestExplorerTitle":           "the fake editor is an sh script",
	"TestGoToFile":                "the fake editor is an sh script",
	"TestSkillsInJobs":            "the fake editor is an sh script",
	"TestEnvNewPopup":             "the fake editor is an sh script",
	"TestCompletionEdit":          "the fake nvim is an sh script",
	"TestCommander":               "the Commander's fake Claude is an sh script",
	"TestCommanderCodex":          "the Commander's fake Codex is an sh script",
	"TestCommanderComputer":       "the Commander's fake Claude is an sh script",
	"TestMachines":                "the fake ssh is an sh script",
	"TestNotifications":           "the fake notifier is an sh command",
	"TestPasteImage":              "the fake screenshot tool is an sh command",
	"TestLivePreview":             "the fake browser is an sh redirect",
	"TestCtrlZNeverSuspendsAgent": "the pane that writes down its keys is sh, stty and dd",
	"TestPhoneAltScreen":          "the full-screen pane is an sh printf",
	"TestVersionsInstall":         "the configured install command is sh",
	"TestSourceControlMenus":      "the copy command (IMUX_COPY_COMMAND) is sh",
	// The hook runs there too (CI saw __clip read the buffer); only the fake
	// clipboard is sh.
	"TestSelectionReachesSystemClipboard": "the copy command (IMUX_COPY_COMMAND) is sh",

	// What only macOS and Linux have.
	"TestClick":                       "macOS and Linux install commands (npm); Windows' are winget's",
	"TestInstallMissingAgent":         "macOS and Linux install commands (npm); Windows' are winget's",
	"TestOnlyTheEngine":               "the fake old multiplexer and the engine are sh scripts",
	"TestOpenPickerAndClose":          "'/'-separated folders (~/code/acme-api)",
	"TestSidebarProjectsNamesChanges": "'/'-separated folders (~/blog)",

	// Latency budgets measured for macOS and Linux: a process starts slower on Windows.
	"TestPaneMenu":      "the menu latency budget of macOS and Linux",
	"TestSessionPicker": "the picker latency budget of macOS and Linux",

	// What Windows' clients cannot have: a theme change paints an attached terminal's
	// background by writing OSC 11 to the client's tty device (D77), and a Windows client has
	// none; it gets the background when it attaches, as on every system.
	"TestThemeTerminalBackground": "a theme change's OSC 11 is written to a client's tty device (D77); Windows clients have none",

	// The fake agent reads the key the watcher sends with the pty in raw
	// mode; whether MSYS' stty can set that on a ConPTY is unverified there.
	// The parser, the state machine and the off case are covered by tests
	// that do run.
	"TestAutoApprove": "the fake agent's stty raw mode",
	"TestPhoneAnswer": "the fake agent's stty raw mode",
}
