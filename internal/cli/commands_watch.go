package cli

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/hamzayogurtcuoglu/i-mux/internal/auto"
	"github.com/hamzayogurtcuoglu/i-mux/internal/bus"
	"github.com/hamzayogurtcuoglu/i-mux/internal/config"
	"github.com/hamzayogurtcuoglu/i-mux/internal/engine"
	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
	"github.com/hamzayogurtcuoglu/i-mux/internal/limits"
	"github.com/hamzayogurtcuoglu/i-mux/internal/paths"
	"github.com/hamzayogurtcuoglu/i-mux/internal/plugin"
	"github.com/hamzayogurtcuoglu/i-mux/internal/sidebar"
	"github.com/hamzayogurtcuoglu/i-mux/internal/skills"
	"github.com/hamzayogurtcuoglu/i-mux/internal/state"
	"github.com/hamzayogurtcuoglu/i-mux/internal/trigger"
	"github.com/hamzayogurtcuoglu/i-mux/internal/watch"
	"github.com/hamzayogurtcuoglu/i-mux/internal/webview"
	"github.com/hamzayogurtcuoglu/i-mux/internal/workspace"
)

func init() {
	register(&command{
		Name:    "__watch",
		Args:    "run|ensure|stop|status",
		Summary: "cmd.internal",
		Hidden:  true,
		Run:     runWatch,
	})
	workspace.EnsureWatcher = func(w *workspace.WS) { _ = watch.Ensure(w.Self) }
	watcherStatus = watch.Status
}

// SnapshotEvery is how often the watcher saves the open projects.
var SnapshotEvery = 30 * time.Second

// SidebarCheckEvery is how often the watcher looks for windows whose
// sidebar was killed.
var SidebarCheckEvery = 10 * time.Second

// keepSidebars brings back the sidebars that were killed (§9.3 "Sidebars
// come back"): a window seen without one in two checks in a row gets it
// again; a new tab, whose sidebar comes a moment after it, never gets two.
func keepSidebars(w *workspace.WS, logger *log.Logger) {
	ctx := context.Background()
	seen := map[string]bool{}
	every := SidebarCheckEvery
	if d, err := time.ParseDuration(os.Getenv("IMUX_SIDEBAR_CHECK")); err == nil && d > 0 {
		every = d // tests
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for range t.C {
		missing, err := w.WindowsWithoutSidebar(ctx)
		if err != nil {
			continue
		}
		next := map[string]bool{}
		for win, pane := range missing {
			if !seen[win] {
				next[win] = true
				continue
			}
			if _, err := w.ToggleSidebar(ctx, pane, "on"); err != nil {
				logger.Printf("sidebar for %s: %v", win, err)
				continue
			}
			logger.Printf("sidebar back in %s", win)
		}
		seen = next
	}
}

// ScheduleCheckEvery is how often the watcher looks for schedules that are
// due (§9.3 "Scheduler", D61).
var ScheduleCheckEvery = 20 * time.Second

// keepSchedules starts the Scheduler's runs that are due, each on its own
// (`imux __auto exec`): at once, then every ScheduleCheckEvery. One started
// is not started again for a minute, while it takes its lock.
func keepSchedules(self string, logger *log.Logger) {
	every := ScheduleCheckEvery
	if d, err := time.ParseDuration(os.Getenv("IMUX_AUTO_CHECK")); err == nil && d > 0 {
		every = d // tests
	}
	recent := map[string]time.Time{}
	check := func() {
		ss, err := auto.Load()
		if err != nil {
			logger.Printf("schedules: %v", err)
			return
		}
		now := time.Now()
		for id, at := range recent {
			if now.Sub(at) >= time.Minute {
				delete(recent, id)
			}
		}
		for _, s := range auto.DueNow(ss, now, recent) {
			if err := auto.Launch(self, s.ID, false); err != nil {
				logger.Printf("schedule %s: %v", s.ID, err)
				continue
			}
			recent[s.ID] = now
			logger.Printf("schedule %s (%s) started", s.ID, s.Name)
		}
	}
	check()
	t := time.NewTicker(every)
	defer t.Stop()
	for range t.C {
		check()
	}
}

// keepTriggers starts the jobs whose event happened (D228): on its own, as
// GitHub may take its time to answer.
func keepTriggers(self string, w *trigger.Watcher, logger *log.Logger) {
	every := ScheduleCheckEvery
	if d, err := time.ParseDuration(os.Getenv("IMUX_AUTO_CHECK")); err == nil && d > 0 {
		every = d // tests
	}
	for ; ; time.Sleep(every) {
		ss, err := auto.Load()
		if err != nil {
			continue // keepSchedules says it
		}
		for _, s := range w.Due(context.Background(), ss, time.Now()) {
			if err := auto.Launch(self, s.ID, false); err != nil {
				logger.Printf("schedule %s: %v", s.ID, err)
				continue
			}
			logger.Printf("schedule %s (%s) started: %s", s.ID, s.Name, s.When)
		}
	}
}

// cliLimited reports a job whose CLI has reached its usage limit.
func cliLimited(w *workspace.WS) func(auto.Schedule) bool {
	return func(s auto.Schedule) bool {
		st, err := state.Read()
		if err != nil || s.CLI == "" {
			return false
		}
		l := st.ActiveLimit(s.CLI, w.Now())
		return l != nil && l.Blocking()
	}
}

// agentPanes calls fn with each agent's pane: its id, project, agent and
// state; the Commander is none.
func agentPanes(ctx context.Context, t *engine.Client, fn func(pane, project, agent, st string)) {
	out, err := t.Run(ctx, engine.Cmd{"list-panes", "-a", "-F", "#{pane_id}\t#{session_path}\t#{@imux_agent}\t#{" + sidebar.OptState + "}\t#{" + sidebar.OptCommander + "}"})
	if err != nil {
		return
	}
	for _, r := range engine.Rows(out, 5) {
		if r[2] != "" && r[4] == "" {
			fn(r[0], skills.Root(r[1]), r[2], r[3])
		}
	}
}

// agentWorks reports whether an agent of a project works, or asks.
func agentWorks(t *engine.Client) func(context.Context, string) bool {
	return func(ctx context.Context, project string) bool {
		busy := false
		agentPanes(ctx, t, func(_, p, _, st string) {
			busy = busy || filepath.Clean(p) == filepath.Clean(project) && (st == sidebar.StateWorking || st == sidebar.StateBlocked)
		})
		return busy
	}
}

// agentsFinished tells the jobs' events of the agents that ended their work.
func agentsFinished(ctx context.Context, t *engine.Client, w *trigger.Watcher, evs []watch.PaneEvent) {
	ended := map[string]bool{}
	for _, e := range evs {
		if e.Kind == watch.EventFinished {
			ended[e.Pane] = true
		}
	}
	if len(ended) == 0 {
		return
	}
	agentPanes(ctx, t, func(pane, project, agent, _ string) {
		if ended[pane] {
			w.Finished(project, agent, time.Now())
		}
	})
}

// newTicker builds the watcher's per-tick work from the config.
var newTicker = func(cfg *config.Config, logger *log.Logger) (watch.Ticker, *engine.Client, error) {
	tc := engine.New(paths.EngineConf())
	set, err := limits.Compile(cfg)
	if err != nil {
		return nil, nil, err
	}
	w, err := workspace.New(cfg)
	if err != nil {
		return nil, nil, err
	}
	w.T = tc
	// A watcher started by a new binary brings the engine config up to date
	// (key bindings, status bar) for sessions started by an older one.
	if err := w.EnsureConf(context.Background()); err != nil {
		logger.Printf("engine config: %v", err)
	}
	go keepSidebars(w, logger)
	go keepMachines(tc, cfg.Notify, logger) // other computers' agents (D73)
	go keepPeers(tc, cfg.Notify, logger)    // linked computers (D161)
	go keepSchedules(w.Self, logger)
	events := &trigger.Watcher{GitHub: trigger.NewGitHub(), Working: agentWorks(tc), Held: cliLimited(w)}
	go keepTriggers(w.Self, events, logger)
	actor := &watch.Actor{W: w, Log: logger}
	keeper := &watch.StatusKeeper{W: w}
	// The plugins' [[on]] entries (D190) get the events notifications do,
	// the limits read and the projects opened.
	pw := &pluginWatch{T: tc, Runner: &plugin.EventRunner{Store: workspace.PluginStore, Bin: w.Self, Log: logger}, Now: time.Now}
	notify := newNotifier(cfg.Notify, tc).Send
	states := &watch.PaneStates{T: tc, Notify: func(ctx context.Context, evs []watch.PaneEvent) {
		notify(ctx, evs)
		pw.panes(ctx, evs)
		agentsFinished(ctx, tc, events, evs)
	}}
	states.Load(context.Background())
	// Auto-approve (D112): the watcher answers the agents' permission prompts
	// from the screens it already reads; with no client attached it keeps
	// reading them, as it does for notifications. IMUX_APPROVE_GIVEUP
	// shortens the wait before a prompt that stayed is left to the user
	// (tests). The words that make a choice an approval are the config's
	// (D113).
	giveUp := time.Duration(0)
	if d, err := time.ParseDuration(os.Getenv("IMUX_APPROVE_GIVEUP")); err == nil && d > 0 {
		giveUp = d
	}
	// Recorded limits set right by their own reset times (a limit read a
	// day late, or one already over).
	if n := watch.Reconcile(); n > 0 {
		logger.Printf("limits: %d set right from their reset times", n)
	}
	approver := &watch.Approver{T: tc, On: cfg.OnPermission == "approve", Log: logger, GiveUp: giveUp, Words: cfg.ApproveWordList()}
	var lastSnap time.Time
	// A new binary or config restarts the watcher: the last one's activity
	// keeps every agent's state as it was.
	seed := map[string]time.Time{}
	if a := bus.ReadActivity(time.Now(), time.Minute); a != nil {
		for p, ms := range a.Changed {
			seed[p] = time.UnixMilli(ms)
		}
	}
	return &watch.Detector{
		T: tc, Patterns: set, Cfg: cfg.Limits, Now: time.Now, Log: logger, Seed: seed,
		OnEvent: func(ctx context.Context, ev watch.Event, clients []watch.Client) bool {
			fresh := newLimit(ev) // before the Actor records it
			cooled := actor.OnEvent(ctx, ev, clients)
			if fresh {
				pw.limit(ctx, ev)
			}
			return cooled
		},
		OnTick: func(ctx context.Context, panes []watch.PaneRow, _ []watch.Client) []engine.Cmd {
			pw.tick(ctx, panes)
			return keeper.Commands(panes)
		},
		OnTickFailed: keeper.Forget,
		// Detached sessions too when something is told of their agents:
		// notifications, auto-approve, or a plugin's entry for an agent's
		// event when the watcher started.
		WatchDetached: cfg.Notify.Enabled || cfg.OnPermission == "approve" || pw.Runner.Wants(plugin.EventAgentDone) ||
			pw.Runner.Wants(plugin.EventAgentNeedsYou) || pw.Runner.Wants(plugin.EventLimitHit),
		Approve: approver,
		OnActivity: func(at time.Time, changed map[string]time.Time, asking map[string]bool) {
			a := &bus.Activity{At: at.UnixMilli(), Changed: map[string]int64{}}
			for p, t := range changed {
				a.Changed[p] = t.UnixMilli()
			}
			_ = bus.WriteActivity(a)
			states.Apply(context.Background(), at, changed, asking)
			// The open projects, for reopening them as they were (D24).
			if at.Sub(lastSnap) >= SnapshotEvery {
				lastSnap = at
				if err := w.SaveSnapshot(context.Background()); err != nil {
					logger.Printf("snapshot: %v", err)
				}
			}
		},
	}, tc, nil
}

func runWatch(e *Env, args []string) error {
	if len(args) != 1 {
		return &UsageError{Msg: i18n.T("cli.usage", "__watch run|ensure|stop|status")}
	}
	switch args[0] {
	case "run":
		engine.Detach() // whoever started it (D175)
		return watch.Run(func(logger *log.Logger) (watch.Ticker, *engine.Client, time.Duration, time.Duration, error) {
			cfg, err := loadConfig(e)
			if err != nil {
				return nil, nil, 0, 0, err
			}
			if cfg.UpdateCheck {
				go checkUpdates(context.Background())
			}
			webview.RemoveOld() // v0.44's terminal browser, replaced by the live preview (D47)
			tk, tc, err := newTicker(cfg, logger)
			return tk, tc, cfg.Limits.PollInterval.Duration, cfg.Limits.IdleInterval.Duration, err
		})
	case "ensure":
		self, err := workspace.Self()
		if err != nil {
			return err
		}
		return watch.Ensure(self)
	case "stop":
		if !watch.Stop() {
			fmt.Fprintln(e.Stdout, i18n.T("watch.not_running"))
		}
		return nil
	case "status":
		if running, pid := watch.Status(); running {
			fmt.Fprintln(e.Stdout, i18n.T("watch.running", pid))
		} else {
			fmt.Fprintln(e.Stdout, i18n.T("watch.not_running"))
		}
		return nil
	}
	return &UsageError{Msg: i18n.T("cli.usage", "__watch run|ensure|stop|status")}
}
