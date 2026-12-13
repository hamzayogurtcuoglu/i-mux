# Reviewr

An i-mux plugin: review an agent's changes like a pull request, then send the comments back to it.

- **Review changes** (prefix R) writes the project's changes, `git diff HEAD` and the new files,
  to a review file and opens it in i-mux's editor beside the agent.
- Write comments on lines that start with `>`, under the lines they are about. A comment above
  a file's first `@@` is about the whole file; one above the first file is about all the changes.
- **Send review** (Plugins… → Reviewr → Send review) sends the comments to the agent as one
  message, each with its file, line and the line itself, then clears them from the review file.

```diff
diff --git a/src/app.py b/src/app.py
--- a/src/app.py
+++ b/src/app.py
@@ -10,4 +10,5 @@ def main():
     setup()
-    run(1)
+    run(2)
> Why 2? The limit is 1 everywhere else.
+    log("done")
```

Reviewing again keeps the comments you have not sent, under the same lines. A review too long for
one message is written beside the review file, and the agent is asked to read it.

## Install

```sh
imux plugin install hamzayogurtcuoglu/i-mux/plugins/reviewr
```

Or from i-mux's Plugins view (📦 on the left panel's rail): **Install from a link…** and the
address above. It needs Python 3 (`python3`, or `py` on Windows) and git.

## Writing one like it

Reviewr is a plain example of the plugin API ([docs/PLUGINS.md](../../docs/PLUGINS.md)):
`imux-plugin.toml` declares two commands that run in the background, and `reviewr.py` does its
work through `imux edit`, `imux panes --json`, `imux send` and `imux notify`, with the variables
i-mux gives a plugin (`IMUX_BIN`, `IMUX_PANE`, `IMUX_PROJECT`, `IMUX_SESSION`,
`IMUX_PLUGIN_DATA`). Its tests: `python3 -m unittest` in this folder.
