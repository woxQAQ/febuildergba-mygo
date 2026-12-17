---
name: mygo-maintenance
description: Maintain Go applications using github.com/egoist/mygo, including UI changes, crash fixes, and dependency upgrades. Apply MyGo-specific lifetime, identity, threading, and testing practices.
---

# MyGo app maintenance

Check the app's pinned MyGo version and existing conventions before changing APIs. Locate its source with `go list -m -f '{{.Dir}}' github.com/egoist/mygo`; read `ui/doc.go` and relevant implementation comments. Read `docs/ui/migration.md` only for major-version upgrades, including minor-version bumps while on `0.x` (for example, `0.2.x` to `0.3.x`, or `1.x` to `2.x`). Confirm API availability against the pinned source.

The native UI rules below apply where the app uses package `ui`; preserve a web app's frontend and typed Go/TypeScript bindings.

## UI lifetime and identity

- In MyGo 1.0 a view mounts once. Use signal bindings for values and `ui.Show`, `ui.For` or `ui.DynamicOn` for structural changes. Read a signal with `Get` where changes must be followed. Use `Peek` for a snapshot inside a region that already tracks the value.
- A mounted `ui.Element` can be kept with `Ref`. Use its `Focused`, `FocusWithin` and `Bounds` on the UI thread. An element disappears when its branch, row or window is removed. Own subscriptions, timers and resources in that scope and release them with `ui.OnCleanup`.
- Bind text to a stable signal per draft. Keeping the same signal and element path lets MyGo carry the caret, selection and native undo history through a dynamic replacement. For a list or table, provide stable unique keys and retain selection and scroll state separately from row positions.

## Input and actions

- Use `OnChange` to commit user edits after a control changes its signal. Programmatic changes also reach effects and watches. Update derived fields in the handler before refreshing their containing region.
- Register `OnShortcut` on the mounted element and `ui.Shortcut` for commands in the window. Check focus routing for text, draft and document undo.
- Use `OnPointer` for captured gestures. Handle cancellation separately from release. Keep drawing callbacks limited to painting.

## State, work, and rendering

- Perform external side effects in handlers or guarded jobs. Keep slow work off the UI thread. Publish results through `Window.Update` or `Context.Post` and reject obsolete results after source changes or window closure. Update signals to change the tree. `Invalidate` only schedules painting.
- Prefer native widgets to preserve keyboard, focus, disabled and accessibility behavior. Follow the app's theme and sizing conventions.

## Verification

- Reproduce UI failures with `ui.NewTester`. Exercise extra frames while elements disappear and return, plus relevant focus, typing, and shortcut behavior.
- Run targeted regression tests, `go tool mygo vet .` for native UI diagnostics, and `CGO_ENABLED=0 go test ./...`. Use race checks when changing shared state, and inspect rendered output or the native app when changing layout/platform behavior, respecting the user's verification preferences.
- For upgrades, preview with `go tool mygo migrate-ui .`, apply with `-write`, and review element lifetimes, reactive dependencies and derived values manually. Verify affected API/lifecycle assumptions against the new pinned source and rerun relevant UI tests. Report remaining platform-specific verification limits.
