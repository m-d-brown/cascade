# ADR 0001: Live terminal UI navigation, abort safety, and log paging

**Status:** Accepted

## Context

Operational cascades, such as system backups, run for minutes while operators monitor task status and inspect call output in `ui.Live`. Three behaviors in the original live display caused accidental cancellations and unnecessary friction:

1. Pressing `q` or `esc` while a run was active canceled the workflow, including from inside the log pane where terminal users habitually press `q` to close a pager.
2. The tree opened in a cursorless watch mode and switched into a separate browse layout on the first arrow key, shifting rows right to add the `▸ ` cursor and changing the header and row folding.
3. The hand-rolled log pane truncated long lines without horizontal scrolling, omitted half-page scrolling, and hid its top and bottom jump keys from the footer.

## Decisions

### Require `ctrl+c` to abort an active run

Neither `q` nor `esc` cancels an active run in the tree view or the log pane. Only `ctrl+c` aborts an in-flight workflow.

Inside the log pane, `q` and `esc` always close the pane and return to the tree. Once a run finishes and remains open for post-run inspection (`keepUp`), `q`, `esc`, and `ctrl+c` exit the display from the tree view. Paused approval prompts retain their explicit single-key menu, including `[q]uit`, because the workflow is already halted awaiting an operator decision.

### Render the cursor-driven tree as the single default mode

The live tree draws every call with the `▸ ` cursor from the first started row, windowed around the selected row to fit the terminal height. Removing the separate cursorless watch mode eliminates the layout jump on the first keypress and keeps navigation controls active throughout the run.

### Page logs with `bubbles/viewport` and advertise controls

The log pane embeds `github.com/charmbracelet/bubbles/viewport`, which is already part of the module's `bubbles` dependency, rather than maintaining a custom offset slicer or shelling out to `$PAGER` (`less`) via `tea.ExecProcess`. Keeping paging inside Bubble Tea preserves live tailing of a running call's filtered lines from `flow.log` without blocking event delivery or approval modals.

Supported log pane controls:

- `↑`/`↓` or `k`/`j`: scroll one line up or down.
- `u`/`d` or `ctrl+u`/`ctrl+d`: scroll half a page up or down.
- `pgup`/`pgdown`, `b`/`f`, or `space`: scroll a full page up or down.
- `g`/`home` and `G`/`end`: jump to the top or bottom of the call's log.
- `←`/`→` or `h`/`l`: pan horizontally across wide lines.
- `enter`: page down, then advance to the next call once at the bottom.
- `q` or `esc`: close the log pane and return to the tree.
- `ctrl+c`: abort an active run or exit a finished display.

The log footer displays the primary bindings, including `g/G top/bottom` and `q/esc back`.

## Consequences

- Operators can inspect logs during long runs and dismiss the log pane with `q` without risking workflow cancellation.
- Tree rendering uses a single windowed cursor view (`viewTree`), removing duplicate layout paths (`viewLive` and `viewBrowse`) and unused subtree-folding helpers (`flattenTree`).
- The `ui` package adds no new module dependencies and keeps `api.txt` unchanged.
- Wide log lines remain readable through horizontal scrolling instead of silent truncation.
