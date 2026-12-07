---
name: prod-build
description: Rebuild the production AI Limits app and install it into /Applications, then relaunch it. Use when asked to "rebuild prod", "build the app", or to see the latest changes in the real app.
---

# prod-build

"Rebuild prod" means the app the user actually runs (`/Applications/AI Limits.app`) must end up on the latest code. Building into `build/` alone is not enough.

1. Build: `go tool mygo build` (output: `build/darwin-arm64/AI Limits.app` and a `.dmg`). Stop and report if it fails.
2. Quit the running app: `pkill -x "AI Limits"` (check with `pgrep -fl "AI Limits"`).
3. Install: `rm -rf "/Applications/AI Limits.app" && cp -R "build/darwin-arm64/AI Limits.app" /Applications/`
4. Launch: `open "/Applications/AI Limits.app"`, then confirm with `pgrep -fl "AI Limits"` that the new process runs from `/Applications`.
5. Report: built, installed, running. Don't claim the change is visible without having launched the new copy.
