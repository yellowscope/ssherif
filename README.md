# SSHerif

A keyboard-driven SSH bookmark manager built with Go and Bubble Tea. Browse
nested groups, search across every server, filter by tags, check reachability,
manage bookmarks in-app, and land directly in a real interactive SSH session.

![SSHerif showing nested groups and live server status](docs/screenshots/production.png)

## Install

Linux and macOS:

```bash
curl -fsSL https://github.com/yellowscope/ssherif/releases/latest/download/install.sh | sh
```

This installs to `~/.local/bin`. Override the destination with
`SSHERIF_INSTALL_DIR`, and make sure that directory is on your `PATH`.

Windows PowerShell:

```powershell
irm https://github.com/yellowscope/ssherif/releases/latest/download/install.ps1 | iex
```

This installs to `%LOCALAPPDATA%\Programs\ssherif` and adds it to the user PATH.

Both installers verify the release checksum before installing.

Requirements:

- Supported platforms: Linux amd64, macOS amd64/arm64, and Windows amd64.
- An OpenSSH-compatible `ssh` client.
- Linux/macOS: `curl` and `tar`, plus `sha256sum` or `shasum`.
- Windows: PowerShell 5.1 or newer.
- Optional: `tmux` for persistent, switchable sessions (Linux/macOS).
- Optional: an OS keychain (Secret Service, macOS Keychain, Windows Credential
  Manager) for stored passwords.

## Build and run

Requirements:

- Go **1.26+**
- An OpenSSH-compatible `ssh` client
- Optional: `tmux` for persistent, switchable sessions
- Optional: an OS keychain (Secret Service, macOS Keychain, Windows Credential
  Manager) for stored passwords

```bash
make build
./bin/ssherif
```

Or `make run` to run with a version derived from git tags.

The config is created automatically on first run:

- Linux: `~/.config/ssherif/config.json`
- macOS: `~/Library/Application Support/ssherif/config.json`
- Windows: `%AppData%\ssherif\config.json`

Override it with `--config <path>` or `SSHERIF_CONFIG`. An example lives in
[`examples/config.json`](examples/config.json).

## Command line

Connect without opening the TUI:

```bash
ssherif user@example.com
ssherif -i ~/.ssh/id_ed25519 -p 2222 user@example.com
ssherif --tmux user@example.com
ssherif --foreground user@example.com
```

Connect options:

- `-i`, `--identity` — private key file (`-i` is the OpenSSH private key, not the
  `.pub` file).
- `-p`, `--port` — SSH port.
- `-l`, `--user` — username, overriding `user@host`.
- `--save` — add the connection to the config if it is not already saved.
  Existing bookmarks are never modified.
- `--group A/B` — group path for `--save`; missing groups are created. Defaults
  to `Saved`.
- `--tmux` — use tmux when available, otherwise warn and fall back to foreground
  ssh.
- `--foreground` — always use foreground ssh.

Manage saved servers and groups:

```bash
ssherif servers
ssherif servers add --name "Web box" --group Production/Web -i ~/.ssh/id_ed25519 deploy@example.com
ssherif servers connect web
ssherif servers connect 1

ssherif groups
ssherif groups add Production/Web/EU --tags prod,eu
```

`servers` prints indexes, names, IDs, targets, and groups. Lists are shown
alphabetically by group path and name; the config file keeps its original order.
`servers connect` accepts an index, server ID, or unique display name. Indexes
are convenient but can change as the config lists are reordered or edited; IDs
and names are stable references. Duplicate host/port/username entries are
rejected.

Group paths use `/` for nesting. Names are matched case-insensitively, and
missing ancestors are created. `groups add` is idempotent and merges tags into an
existing final group. Groups are listed alphabetically by full path.

Manage live tmux sessions:

```bash
ssherif sessions
ssherif sessions attach 1
ssherif sessions attach ssherif-web
ssherif sessions attach web
```

Sessions ignore `settings.sessionMode`; they only require tmux. `sessions attach`
accepts the row index, exact session name, or server ID (newest session). Use
`Ctrl+]` to detach and keep the session running. Detaching from a session
started on the command line (`--tmux`, `servers connect`, or `sessions attach`)
opens the SSHerif TUI instead of returning to the shell; scripted, non-terminal
invocations still exit normally.

Back up, export, and import the config:

```bash
ssherif config backup
ssherif config backups
ssherif config revert
ssherif config revert config-20261224-153045.123456789.json

ssherif config export backup.json
ssherif config export > backup.json
ssherif config import backup.json
ssherif config import --settings shared.json
ssherif config import --replace backup.json
cat backup.json | ssherif config import -
```

`config backup` creates a timestamped copy of the raw config before you make
risky manual edits. Backups live in a `backups` folder next to the active config
file (usually `~/.config/ssherif/backups/`), and the newest 10 are kept.

`config backups` lists them newest first, and `config revert` restores the newest
one. Pass a filename from the list to restore a specific backup. Reverting does
not create another backup; the selected backup file stays on disk.

`config export` writes settings, credential definitions, servers, and groups as
JSON, either to a file or to stdout when no file (or `-`) is given. `config
import` reads a file or stdin and merges it into the current config by default:
servers with the same host, port, and username are skipped, matching groups are
merged, and local settings stay unchanged unless `--settings` is passed. Use
`--replace` to overwrite the current config completely. Every import into an
existing config first saves a dated backup automatically; if the import is
invalid, the config is left untouched.

Passwords are stored in the OS keychain and are never included in exports or
backups. Exports and backups only contain password references. After importing,
missing keychain entries are reported with the `ssherif secret set <ref>` command
needed to set them. Use `ssherif config help` for the full command reference.

Update to the latest release in place:

```bash
ssherif update
```

The command downloads the matching release asset, verifies its checksum, and
replaces the running executable. `SSHERIF_REPO`, `SSHERIF_DOWNLOAD_BASE`, and
`GITHUB_TOKEN` are supported for mirrors, private repositories, and API rate
limits.

`servers`, `groups`, `sessions`, `secret`, `config`, `update`, `help`, and
`version` are reserved subcommands. To connect to a host with one of those names,
use `user@host`.

## Keys

Action shortcuts require `Ctrl` by default so accidentally typing in the list
does not open a mode. Instead, just start typing in the branch list to search:
the first printable character opens search pre-filled with that character, and
arrows/`PgUp`/`PgDn` move the cursor. `Ctrl+W` or `/` opens an empty search.

To use the older single-letter shortcuts, choose **Single keys** under **Key
style** in Settings (`Ctrl+O`) or set `settings.keyStyle` to `"single"` in the
config; in that mode letters remain actions and `j`/`k`/`h`/`l` still navigate.
Action letters are always lowercase; no action depends on Shift or Caps Lock.
Typing to search is controlled separately by **Type to search** /
`settings.typeToSearch` (`"auto"` enables it for Ctrl shortcuts and disables it
for Single keys; `"on"` and `"off"` override that).

| Action | Ctrl style | Single key |
| --- | --- | --- |
| Move | `↑`/`↓` (`k`/`j` when not typing) | `↑`/`↓` / `k` `j` |
| Move one page | `PgUp` / `PgDn` | `PgUp` / `PgDn` |
| Open group or connect | `Enter` (`→` opens groups; servers need `Enter`) | `Enter` / `→` / `l` for groups |
| Go up | `←` / `Esc` | `←` / `h` / `Backspace` / `Esc` |
| Search all servers | Type / `Ctrl+W` / `/` | `/` |
| Filter by tags | `Ctrl+T` | `t` |
| Foreground ssh (bypass tmux) | `Ctrl+F` | `f` |
| Add server / group | `Ctrl+A` / `Ctrl+G` | `a` / `g` |
| Import hosts from `~/.ssh` | `Ctrl+U` (`Ctrl+I` is Tab) | `i` |
| Edit / delete | `Ctrl+E` / `Ctrl+D` | `e` / `d` |
| Set or rotate password | `Ctrl+P` | `p` |
| Manage saved credentials | `Ctrl+K` | `c` |
| Refresh status / reload config | `Ctrl+R` / `F5` | `r` / `F5` |
| Live sessions (attach / kill / refresh) | `Ctrl+L` | `s` |
| Options (Settings) | `Ctrl+O` | `o` |
| AI assistant (shown once configured) | `Ctrl+Y` | `y` |
| Save the current form | `Ctrl+S` | `Ctrl+S` |
| Detach a live session (keeps it running) | `Ctrl+]` | `Ctrl+]` |
| All shortcuts for the current page | `F1` | `F1` |
| Full manual and key reference | `F2` | `F2` |
| Quit | `Ctrl+Q` / `Ctrl+C` | `q` / `Ctrl+C` |
| Select / open / scroll | Mouse click / wheel | Mouse click / wheel |

The footer pins the help keys (`F1 keys`, `F2 help`) on the left on every
page, and keeps `Ctrl+O settings` visible on browse pages including the root.
Other hints are trimmed as needed; press `F1` from any screen or dialog to see
every shortcut for that current page, and `F2` for the full manual.

Dialogs use `↑`/`↓` (or `j`/`k`) and `Enter`, with `Esc` to cancel. Hold `Shift`
while dragging to use your terminal's native text selection.

## Browsing and searching

`Enter` opens a group or connects to a server. Press `Ctrl+F` to connect with
foreground ssh when you want to bypass tmux for one connection. Start typing to
search the whole tree (or press `Ctrl+W`/`/` for an empty search), and use
`Ctrl+T` to filter by tags. While searching, arrows or `Ctrl+P`/`Ctrl+N` move
the selection and `Esc` clears the search. Search matches display name, host,
username, description, tags, group names, group tags, and saved credential
names.

Group tags are inherited by every server beneath them. Prefix a search with `#`
to match tags only, e.g. `#prod web` finds servers tagged with both `prod` and
`web`. Multiple terms and selected tags are ANDed.

## Managing servers

Press `Ctrl+A` to add a server; the **Group** field defaults to where you are,
and `Enter` lets you pick the top level or another group. Create groups with
`Ctrl+G`.

To move a server, press `Ctrl+E`, change its **Group**, and save with `Ctrl+S`. If you
leave a form with unsaved changes, SSHerif asks whether to save, keep editing, or
discard. PgUp/PgDn and mouse work throughout.

## Authentication

The server form's **Auth** field cycles through these modes with `←`/`→` or
space:

- **SSH config/agent** — use `~/.ssh/config`, `ssh-agent`, and your default
  identities.
- **Key file** — offer only the chosen key (`-i` with `IdentitiesOnly=yes`).
  Load passphrase-protected keys into `ssh-agent`.
- **Password** — the login password is stored in the OS keychain. Leave it
  blank to have ssh prompt at login; set it later with `Ctrl+P`.
- **Key + password** — try the key first, then the keychain password.
- **Saved credential** — use a named username/password pair from the credential
  store.
- **Key + saved credential** — try the key first, then the saved credential.

Passwords never live in the config file, only a keychain reference. The form
shows `***** already set` when a secret exists; leave it blank to keep it.

In the key path field, type a prefix such as `~/.ssh/id_` and press `Tab` to
complete, or press `Ctrl+O` to pick from keys in `~/.ssh`.

## Saved credentials

Press `Ctrl+K` to manage reusable named username/password pairs:

- `Ctrl+A` — add a credential
- `Ctrl+E` / `Enter` — edit its name or username
- `Ctrl+P` — rotate its password
- `Ctrl+D` — delete it (only when no server uses it)

Pick one in the server form via the **Credential** field; the picker can also
create a new one with `Ctrl+N`. A credential's username always wins over the
server's Username field.

## Importing hosts

Press `Ctrl+U` to scan local OpenSSH files. SSHerif reads plaintext entries from
`~/.ssh/known_hosts` (hashed entries are skipped) and each `Host` alias plus its
`HostName`, `User`, and `Port` from `~/.ssh/config`.

Press `Ctrl+W` to filter, move with `↑`/`↓`, toggle with `space`, import with
`Enter`, and cancel with `Esc`. Hosts with the same host and port are skipped. Imports go
into the open group, or an `Imported` group at the top level.

## Why use tmux?

Foreground ssh runs a normal `ssh` process in your terminal: the connection
lasts only while it is open, only one runs at a time, and SSHerif returns when
ssh exits. tmux instead makes each SSH connection a persistent session. That
brings several benefits:

- Long-running jobs, logs, and shells keep running when you detach or leave
  SSHerif, so a dropped terminal does not kill your work.
- Switch between several servers without disconnecting or signing in again.
- Detach with `Ctrl+]` and reattach later from the Sessions screen (`Ctrl+L`).
- Survive an accidental terminal close or TUI crash and pick up where you left
  off.
- Sessions use a dedicated tmux server, so your own tmux sessions stay untouched.

Without tmux, SSHerif uses foreground ssh. Press `f` to bypass tmux for one
connection when you prefer that behavior.

Install tmux with your package manager if it is missing:

- Debian/Ubuntu: `sudo apt install tmux`
- Fedora: `sudo dnf install tmux`
- Arch: `sudo pacman -S tmux`
- macOS: `brew install tmux`

Windows does not support tmux, so SSHerif uses foreground ssh there.

## Live sessions

With `tmux` installed, SSHerif keeps multiple SSH connections alive and switches
between them using a dedicated tmux server (your own tmux sessions are left
alone).

- Connecting runs SSH inside a tmux session and attaches the TUI to it.
- `Ctrl+]` detaches and returns to SSHerif while the connection keeps running.
- Type `exit` or `Ctrl+D` in the remote shell to end the connection.
- Press `Ctrl+L` to attach to, kill (`Ctrl+X`), or refresh (`Ctrl+R`) live
  sessions. In the session picker, `Ctrl+N` starts a new session.
- Connecting to a server that already has sessions opens a picker: choose an
  existing session or **New session** (default is the newest live session).
- Quitting asks whether to keep sessions running or kill them.

Set `settings.sessionMode` in the Settings screen (`Ctrl+O`) or config: `auto` uses
tmux when available, `tmux` requires it, and `single` always uses foreground
ssh. Windows has no tmux, so `auto` behaves like `single` there.

## Local shell

A built-in **Local shell** row appears at the top level of Browse (and in
search results). Press `Enter` to open a local tmux shell on this machine using
`$SHELL` in your home directory — no SSH connection is involved. Existing local
shells appear in the normal session picker and Sessions screen with a `[local]`
badge, so attach/detach/kill behave like other tmux sessions.

You can target Local shell with the AI assistant (`Ctrl+Y`); commands run on
your local machine and are recorded in the AI audit log with the local target.
Local shell requires tmux.

## AI assistant (experimental)

With tmux available and an OpenAI-compatible endpoint configured, SSHerif can
ask a model to inspect the selected server and run shell commands in a
dedicated AI tmux session. AI shortcuts and hints only appear once tmux, the
endpoint/model, and an API key are set up; Settings remains available so you
can configure them.

- Press `Ctrl+Y` (or `y` in single-key style) on a server in Browse, on the
  built-in **Local shell** row, or on a live session in the Sessions screen, to
  open the AI overlay.
- Configure `aiBaseUrl`, `aiModel`, `aiKeyRef`, `aiAuditLog`, and
  `aiAutoApproveReadOnly` in Settings (`Ctrl+O`). The default key reference is
  `ai:api-key`. Focus **AI key ref** and press `Enter` to set or replace the
  API key in the OS keychain (masked prompt with confirmation); the key never
  goes into `config.json`. You can also run `ssherif secret set ai:api-key`, or
  provide `SSHERIF_AI_API_KEY` (`OPENAI_API_KEY` also works as a fallback).
- The model can call `list_sessions` and `run_command`. Commands must be
  single-line and are executed in the AI tmux session named
  `ssherif-ai-<serverID>`, which has a distinct status bar and an `[AI]` badge
  in the Sessions screen and `ssherif sessions list`. Normal reconnect pickers
  skip AI sessions.
- AI tmux sessions stay open after commands complete, when you close the AI
  overlay, and when you quit with the default **Keep them running and quit**
  option, so you can attach later for auditing. Killing an AI session shows an
  explicit `[AI]` warning, and the quit dialog notes when killing all sessions
  also ends AI audit sessions; the audit log itself remains.
- Command output is captured with tmux `pipe-pane`, stripped of ANSI escapes,
  bounded in size, and timed out with `Ctrl+C` if it runs too long.
- **AI audit log** defaults to **On** and appends JSON Lines records to
  `ai-audit.log` next to `config.json` (timestamp, server, session, command,
  status, duration, bounded output, truncation metadata, error). Set
  **AI audit log** to **Off** in Settings to disable creating or writing the
  file. Audit output can contain sensitive data, so disable it if needed.
- By default every command asks for approval: **Approve**, **Deny**, **Edit**,
  **Always**, or **Explain**. **Always** only auto-approves commands on the
  conservative read-only allowlist; destructive patterns are flagged and still
  require approval.
- Every approval dialog automatically generates a brief three-line summary
  (what it does, why, risk) inline without blocking `Approve / Deny / Edit /
  Always`; the labels are bold/accented with aligned wrapping. Acting early
  cancels the explain request. **Explain** retries or regenerates the summary,
  and `Ctrl+T` fetches a structured technical breakdown on demand and toggles
  back to the summary; both are cached per pending command.
- The assistant works iteratively when a request needs investigation: it can
  keep proposing diagnostic commands within the same turn, and approval dialogs
  show its brief finding/rationale above the command. When it needs a decision
  it offers **Continue** / **Stop**; hitting the step cap (default 8 steps per
  batch) offers the same Continue/Stop checkpoint instead of failing.
- Final answers are prompted to stay scannable (short plain summary plus at
  most three bullets). In the overlay, `Ctrl+T` toggles the latest final answer
  between the summary and an on-demand technical breakdown.
- Inside the overlay, `Ctrl+O` attaches to the AI session so you can watch it;
  the turn resumes after you detach with `Ctrl+]`. `Esc` closes and cancels the
  current turn.
- If the server needs interactive login (such as an unsaved password or key
  passphrase), SSHerif shows an `AI session needs login` instruction screen.
  Press `Enter` to connect, complete the login in the AI tmux session, then
  press `Ctrl+]` to return; the pending prompt/command resumes automatically.
  `Esc` backs out to the needs-login overlay, where `Ctrl+O` reopens the
  instructions.
- Closing the AI overlay with `Esc` asks what to do with a live AI session:
  **Close AI session and close** (default, kills only the AI tmux connection;
  the audit log remains), **Keep AI session running and close**, or **Stay in
  AI Assistant**. If no AI session is running, the overlay closes immediately.

The AI feature is experimental and purely additive: without an endpoint
configured, the rest of SSHerif works exactly as before.

## Availability checks

The status dot comes from a lightweight TCP dial to `host:port`, with
configurable timeout and concurrency. It does not follow `~/.ssh/config` aliases
or proxies yet, so use real hostnames for accurate status. Press `Ctrl+R` to refresh.

- `●` green: reachable
- `●` red: unreachable
- spinner: pending
- `○` gray: unknown

## Settings

Press `Ctrl+O` to change the key style, type to search, session mode, AI
endpoint, key reference, AI audit log, auto-approval, and the `ssh`/`tmux`
executables. Blank values look up the command in `PATH`; a path or
`~/`/`$VAR` value is used directly. Values apply immediately and are saved to
the config. AI is enabled when tmux is available and both `aiBaseUrl` and
`aiModel` are set with an API key available.

**Warning:** AI features are experimental. AI can propose and run commands that
change or delete data; review every command carefully before approving.
Settings shows this warning directly above the AI fields.

## License

SSHerif is licensed under the GNU General Public License v3.0. See
[`LICENSE`](LICENSE).
