# pi_loc_env_wizard — pi / oh-my-pi × MiniCPM Quick Integration Wizard

This project is for one purpose only: **quickly set up an integrated environment between pi / oh-my-pi and the MiniCPM model family (openbmb)**.

It creates a virtual directory — a separate `.pi-agent\` / `.omp-agent\` config directory next to the scripts — and at runtime pins the tools into `PI_CODING_AGENT_DIR`. Tools only recognize this configuration; they **do not read or write global `~/.pi/agent` or `~/.omp/agent`, do not modify system environment variables, and leave no trace on exit**. Everything works from the directory where it is launched.

The wizard starts by **selecting one agent type** (`pi` or `oh-my-pi`) — this session's choice is fixed. Per-agent archives live under `my-pis\.pi\` and `my-pis\.omp\` respectively. **The shared model library is fixed to the `models\` subdirectory of the exe's directory**, decoupled from the project directory: wherever the exe is copied, the model library travels with it; `my-pis` parameters only control where the environment project lands.

Pure-Go standard-library implementation; generation is statically produced and platform-independent (it can generate Windows artifacts from a Linux host).

## Prerequisites

Install pi or oh-my-pi first (per the wizard's startup selection):

```bash
npm i -g @earendil-works/pi-coding-agent    # pi (also `bun install -g`)
npm i -g @oh-my-pi/pi-coding-agent          # oh-my-pi, command is `omp` (also `bun install -g`)
```

## Usage

```bat
build.cmd                     rem Build: wizard pi-env.exe + pi-env, launcher pi-ui.exe + pi-ui
pi-loc-env-wizard my-pis      rem Run; auto-creates the directory if it does not exist
```

Main menu: `1) New environment` `2) Open environment` (can re-select models/platforms and regenerate) `3) List environments` `q) Quit`.

Creating a new environment: input the environment name → pick models from the shared library → select default model → pick platform → generate artifacts.

## pi-ui — environment one-click launcher

Build also generates `pi-ui.exe` (Windows) and `pi-ui` (this platform, Linux/macOS build).

Place `pi-ui` in the `my-pis` root directory (same level as `.pi\` / `.omp\`), and run it from the command line:

- At startup, select the platform subdirectory based on the current system: Windows → `win\`, macOS → `mac\`, Linux → `linux\`.
- Under the exe's directory, scan `.pi\<environment>\` and `.omp\<environment>\`, and only list artifacts of the correct platform (e.g. `runpi / runomp`) — falls back to `*-loc` pure-isolated scripts when the main script is absent.
- Input the number to execute the corresponding script directly. **The working directory stays at pi-ui's current directory (project root)**; scripts do not `cd`, so isolated configs remain pinned next to the script in `.pi-agent\` / `.omp-agent\`. Behavior is identical to running the script manually in a terminal. stdio is fully passthrough (interactive TUI is available out of the box); exit code is the script's exit code; `q` quits.
- The list also shows the default models recorded in `setup.toml` (hidden if unreadable).

## Example

Walk through a full example using oh-my-pi + MiniCPM5-15B:

```bash
$ pi-loc-env-wizard my-pis        # auto-creates my-pis if not exists
Select agent: 2                   # oh-my-pi (command omp)
Select menu option 1 New environment
Environment name: mini-15b
Shared library empty → auto-generates example model file next to the exe (apiKey defaults to env var OPEN_BMB_API_KEY, editable)
Select model: 1                   # openbmb/MiniCPM5-15B-A2.5B
Select platform: 1                # win
```

Result:

```
my-pis\.omp\mini-15b\win\
├── runomp.cmd          One-click run: pre-set default model, all other params forwarded
├── runomp-loc.cmd      Pure isolated start: no default model, omp's params/subcommands forwarded as-is
├── .omp-agent\         ← virtual directory (all config and sessions for this env live here)
│   ├── models.yml      openbmb provider + model definition
│   └── config.yml      default model role: openbmb/MiniCPM5-15B-A2.5B
└── README.txt
```

Copy the entire `win\` folder to any directory on a Windows machine, run `runomp.cmd` and you enter an interactive TUI with the default model `openbmb/MiniCPM5-15B-A2.5B`. Everything outside that directory for omp / pi remains unchanged.

## model_*.toml — shared model library (one file per model, works for both agents)

The library always lives under `models\` in the exe's directory (does not change with `my-pis` parameters or current directory).

Example `models/model_minicpm5.toml` (auto-generated when the shared library is empty at wizard startup):

```toml
# model_minicpm5.toml — model library example (one file holds one model)
# Filename must be model_*.toml; all fields refer to pi_loc_env_wizard/README.md
# Two apiKey write forms (security controlled by the user):
#   apiKey = OPEN_BMB_API_KEY    no quotes → env var name (must be [A-Za-z_][A-Za-z0-9_]*)
#                 generates a config referencing the variable; set it before running (Windows: setx OPEN_BMB_API_KEY "yourkey")
#   apiKey = "xxxxxxxxxxxxx"     with quotes  → plaintext key, written verbatim
provider = "openbmb"
id = "MiniCPM5-15B-A2.5B"
name = "MiniCPM5-15B"
baseUrl = "https://api.modelbest.cn/v1"
apiKey = OPEN_BMB_API_KEY
api = "openai-completions"
reasoning = true
input = ["text"]
contextWindow = 128000
maxTokens = 8192
```

Required fields: `provider`, `id`, `baseUrl`. `name` defaults to `id`; `api` defaults to `openai-completions`; `reasoning` defaults to `false`; `input` defaults to `["text"]` (multimodal `["text","image"]`); `contextWindow` defaults to 128000; `maxTokens` defaults to 8192. **To add other models, just drop another `model_*.toml` next to the exe** — the wizard will show them as additional selections.

### Two apiKey write forms

| TOML form | Meaning | Generated config |
|---|---|---|
| `apiKey = "xxxxxxxxxxxxx"` | with quotes → plaintext key, written verbatim | the key is the literal value in pi/omp configs |
| `apiKey = OPEN_BMB_API_KEY` | no quotes → env var name (must be `[A-Za-z_][A-Za-z0-9_]*`) | pi → `"apiKey": "$OPEN_BMB_API_KEY"`; omp → `apiKey: OPEN_BMB_API_KEY` (omp first looks up the env var, falls back to the literal) |

When using the env-var form, set the variable before running, e.g. Windows `setx OPEN_BMB_API_KEY "yourkey"` (new terminal takes effect), Linux/macOS `export OPEN_BMB_API_KEY="yourkey"`. The run script detects the variable at startup and warns via stderr when missing (does not affect parameter forwarding); README.txt notes the required variable too. Without the variable, pi marks the model unavailable (with clear error), while omp silently falls back to the literal string and only 401s on actual request — so don't forget to set it.

The `apiKey` bare-value form is an extension convention of this wizard's parser (strict TOML does not allow it), so use only `models/`, `.pi/`, `.omp/` with other TOML tools to rewrite model files. Leave `apiKey = ""` for unauthenticated local endpoints.

## Generated launch scripts (two per platform, pick one)

| Script | Behavior | Use |
|---|---|---|
| `runpi` / `runomp` | Pre-set `--model <default>` and `--models "..."`, forward all other params | Daily chat / TUI / `-p` queries |
| `runpi-loc` / `runomp-loc` | No default model; set only isolated paths; params and subcommands forwarded as-is | `pi config`, `omp models`, etc. subcommand shapes |

pi/omp differences: config files are `.pi-agent\{models.json,settings.json}` (JSON) / `.omp-agent\{models.yml,config.yml}` (YAML). `--models` uses glob `"openbmb/*"` for pi; comma-separated full names for omp. `.cmd` files are pure ASCII (cmd's `chcp 65001` mid-line breaks line parsing); keep Chinese comments only in `.sh` and README.txt; model provider/id must stay ASCII.

Note: when `apiKey` uses the quoted form, the generated content contains plaintext keys — do not commit `models/`, `.pi/`, `.omp/` to public repos. The env-var (unquoted) form generates configs without keys and is safe to publish.