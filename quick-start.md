# Quick-Start: pi / oh-my-pi + MiniCPM Integration Wizard

## One line

```bash
pi-loc-env-wizard my-pis
```

Creates a virtual environment next to the scripts and generates isolated agent configs under `.pi-agent\` / `.omp-agent\`.

## What you'll get

- `runpi.cmd` / `runpi-loc.cmd` — pre-set default model, all params forwarded
- `runomp.cmd` / `runomp-loc.cmd` — same for oh-my-pi (command `omp`)
- `pi-ui.exe` / `pi-ui` — one-click launcher (place in `my-pis/`)
- `.pi-agent\` / `.omp-agent\` — per-agent config (model definition, settings, history)
- `models/model_*.toml` — shared library with MiniCPM models

## Full walkthrough

See [readme.md](readme.md) for the detailed guide.

## Prerequisites

```bash
npm i -g @earendil-works/pi-coding-agent    # pi
npm i -g @oh-my-pi/pi-coding-agent          # oh-my-pi (command: omp)
```

## Notes

- All artifacts live under the `exe` directory's `models/` and `.pi-agent/` / `.omp-agent/` (decoupled from your project dir).
- The shared library always lives next to the exe, not in `my-pis/`.
- Keep `apiKey = OPEN_BMB_API_KEY` form for safe publishing; plaintext keys (`"xxxxxxx"`) for local testing.