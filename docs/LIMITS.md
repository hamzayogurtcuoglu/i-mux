# `imux limits`

`imux limits` shows, for each agent, the usage limit i-mux last saw on its screen and the usage it
can count from local session files. It reads local files only and makes no network calls of its own; for
OpenCode Go it asks OpenCode, which asks opencode.ai with the key you connected in OpenCode.
Inside the workspace the pane menu's **Limits** item opens it in a popup (`imux limits --pager`).

```
AGENT    STATUS                 USAGE (local data)
Claude   ⛔ limited until 15:00  last 5 h: 42 replies · 310.5K in / 28.1K out · 12.4M cache read
                                "5-hour limit reached ∙ resets 3pm" (seen 12 min ago)
Antigravity ● ok                today: 8 requests · 41.2K in / 3.9K out
Copilot  not installed          this month: 0 premium requests
Codex    ◐ approaching a limit  5 h window 81% used (resets 15:40) · weekly 23% used (resets Nov 8 09:00)

Usage is counted from local session files. For exact plan percentages, see CodexBar (brew install --cask codexbar).
```

| Agent | Usage shown | Source |
|---|---|---|
| Claude | replies and tokens in the last 5 hours; the plan's 5-hour and weekly windows, or a Claude gateway's spend limit, while they hold | `message.usage` of recently modified session files, read backwards, deduplicated by `message.id`; the windows Claude gives its status line (`imux __statusline claude`, recorded in `~/.imux/usage/claude.json`) |
| Antigravity | requests (model replies) and tokens today, local time | conversations in every project modified today (`~/.gemini/antigravity-cli/brain/*/…/transcript_full.jsonl`) |
| Copilot | the plan's monthly quota while its period holds; AI credits and premium requests this calendar month on this computer | the newest `quotaSnapshots.premium_interactions` (older Copilot versions only); each call's `session.usage_record` this month, and the growth of each session's `session.usage_checkpoint` / `session.shutdown` total since the month began |
| Codex | the newest rate-limit percentages and reset times | `token_count` events with `rate_limits` (newer Codex versions only; otherwise "n/a") |
| OpenCode | with an OpenCode Go plan: the 5-hour, weekly and monthly use and reset times; always: tokens in the last 5 hours | `opencode api experimental.usage.limits` (OpenCode 2); `session_v2` in `opencode.db` |

**Accounts.** An agent run with an environment (`imux env`, 🔑 in the sidebar) is another
account: a Claude pane with 🔑 `glm` uses a GLM plan, one with 🔑 `work` a company gateway. Each
account has its own limit (`claude`, `claude@glm` in `~/.imux/state.json`) and its own Claude
reading (`~/.imux/usage/claude.json`, `claude@glm.json`), and the panel shows a row for each
account that has one (`Claude 🔑 work`). A plan or spend window at 100 % or more marks its
account limited until the window resets; a spend limit can go above 100 % and is shown as it is.
A gateway gives the dollars only every few minutes: a reading without them keeps the last ones of
the same period.

A reading that no longer holds is not drawn. A Claude window whose reset time has passed is left
out; with none left, the panel says when Claude last reported, and shows the last line of your own
Claude status line that had a percentage or an amount of money in it (a company gateway often
shows its budget there; Claude reports no plan usage with an API key or such a gateway). A Copilot
quota past its reset date is named with the date Copilot wrote it: newer Copilot versions no longer
write it to their files, and `/usage` in Copilot shows it. The quota's figures carry no unit: on
Copilot's AI-credit billing they are AI credits, on the older one premium requests.

## JSON (`imux limits --json`)

Field names are stable; new fields may be added.

```json
{
  "generated_at": "2026-11-05T14:32:00Z",
  "agents": [
    {
      "agent": "claude",
      "name": "Claude Code",
      "installed": true,
      "status": "limited",
      "limit": {
        "at": "2026-11-05T12:01:07Z",
        "text": "5-hour limit reached ∙ resets 3pm",
        "reset_at": "2026-11-05T15:00:00+03:00",
        "expires_at": "2026-11-05T15:00:00+03:00",
        "source": "screen",
        "pane": "%1",
        "severity": "limit"
      },
      "usage": {
        "window": "5h",
        "from": "2026-11-05T09:32:00Z",
        "replies": 42,
        "input_tokens": 310500,
        "output_tokens": 28100,
        "cache_read_tokens": 12400000,
        "cache_write_tokens": 81000,
        "sessions": 3
      }
    }
  ]
}
```

| Field | Meaning |
|---|---|
| `agents[]` | one entry per agent, in the configured `order` |
| `env` | another account's environment (`glm`); absent for the agent's own row |
| `lines` | the panel's lines under the row's name, as data: `{"kind": "bar", "label", "percent", "resets_at"}` or `{"kind": "text", "text"}` (the phone draws these) |
| `agent`, `name`, `installed` | id (`claude`, `antigravity`, `copilot`, `codex`, `opencode`), product name, whether its CLI was found |
| `status` | `limited` (a limit was seen and has not expired, or a window is at 100 % or more: `limit.source` is then `usage`), `warn` (an "approaching" message was seen) or `ok` |
| `limit` | present when `status` is not `ok`: the record from `~/.imux/state.json` (`reset_at` is omitted when the message had no reset time; `expires_at` is then `at` + `limits.default_expiry`) |
| `usage.window` | `5h` (Claude), `today` (Antigravity), `month` (Copilot), `latest` (Codex), `opencode` (OpenCode) |
| `usage.from` | start of the window (local midnight for `today`, the first of the month for `month`) |
| `usage.replies` | assistant replies (Claude: unique `message.id`s; Antigravity: model replies) |
| `usage.*_tokens` | token counts; zero values are omitted |
| `usage.premium_requests` | Copilot premium requests this month on this computer (a session resumed this month counts only this month's part) |
| `usage.ai_credits` | Copilot AI credits this month on this computer (`totalNanoAiu` / 10⁹ of each call) |
| `usage.copilot_quota` | Copilot's plan quota as it last wrote it: `entitlement`, `used`, `used_percent`, `unlimited`, `resets_at`, `at` (when written) and `expired` (its reset date has passed: a past period's figures) |
| `usage.sessions` | session files that contributed |
| `usage.opencode_go` | OpenCode with a Go plan only: `five_hour`, `weekly` and `monthly`, each `{"used_percent", "limited", "resets_at"}`; absent without Go data |
| `usage.rate_limits` | Codex, and Claude's windows that still hold: `{"At", "PrimaryUsedPercent", "PrimaryResetsAt", "SecondaryUsedPercent", "SecondaryResetsAt"}` (a window absent from Claude's reading has a zero `…WindowMinutes`); absent when there is none |
| `usage.spend` | Claude behind a Claude gateway, while it holds: `{"used_percent", "resets_at", "used_usd", "limit_usd", "period"}` (the dollars and `period` only from a gateway that gives them) |
| `usage.reported_at` | Claude: when it last reported its plan's windows, whether or not they still hold |
| `usage.status_line` | Claude: `{"text", "at"}`, the last line of your own status line with a percentage or money in it |
