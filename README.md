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

## Keys

| Key | Action |
| --- | --- |
| `↑` / `k`, `↓` / `j` | Move |
| `PgUp` / `PgDn` | Move one page |
| `Enter` | Open group or connect |
| `→` / `l` | Open group (servers need `Enter`) |
| `←` / `h` / `Backspace` | Go up |
| `/` | Search all servers |
| `t` | Filter by tags |
| `a` / `g` | Add server / group |
| `i` | Import hosts from `~/.ssh` |
| `e` / `d` | Edit / delete |
| `p` | Set or rotate a password in the keychain |
| `C` | Manage saved credentials |
| `r` / `R` | Refresh status / reload config |
| `s` | Live sessions: attach, kill, refresh |
| `S` | Settings: session mode and SSH/tmux executables |
| `Ctrl+]` | Detach a live session (keeps it running) |
| `?` | Manual and key reference |
| `q` / `Ctrl+C` | Quit |
| Mouse click / wheel | Select or open a row / scroll lists |

Dialogs use `↑`/`↓` (or `j`/`k`) and `Enter`, with `Esc` to cancel. Hold `Shift`
while dragging to use your terminal's native text selection.

## Browsing and searching

`Enter` opens a group or connects to a server. Press `/` to search the whole
tree and `t` to filter by tags. Search matches display name, host, username,
description, tags, group names, group tags, and saved credential names.

Group tags are inherited by every server beneath them. Prefix a search with `#`
to match tags only, e.g. `#prod web` finds servers tagged with both `prod` and
`web`. Multiple terms and selected tags are ANDed.

## Managing servers

Press `a` to add a server; the **Group** field defaults to where you are, and
`Enter` lets you pick the top level or another group. Create groups with `g`.

To move a server, press `e`, change its **Group**, and save with `Ctrl+S`. If you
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
  blank to have ssh prompt at login; set it later with `p`.
- **Key + password** — try the key first, then the keychain password.
- **Saved credential** — use a named username/password pair from the credential
  store.
- **Key + saved credential** — try the key first, then the saved credential.

Passwords never live in the config file, only a keychain reference. The form
shows `***** already set` when a secret exists; leave it blank to keep it.

In the key path field, type a prefix such as `~/.ssh/id_` and press `Tab` to
complete, or press `Ctrl+O` to pick from keys in `~/.ssh`.

## Saved credentials

Press `C` to manage reusable named username/password pairs:

- `a` — add a credential
- `e` / `Enter` — edit its name or username
- `p` — rotate its password
- `d` — delete it (only when no server uses it)

Pick one in the server form via the **Credential** field; the picker can also
create a new one with `n`. A credential's username always wins over the server's
Username field.

## Importing hosts

Press `i` to scan local OpenSSH files. SSHerif reads plaintext entries from
`~/.ssh/known_hosts` (hashed entries are skipped) and each `Host` alias plus its
`HostName`, `User`, and `Port` from `~/.ssh/config`.

Search by typing, move with `↑`/`↓`, toggle with `space`, import with `Enter`,
and cancel with `Esc`. Hosts with the same host and port are skipped. Imports go
into the open group, or an `Imported` group at the top level.

## Live sessions

With `tmux` installed, SSHerif keeps multiple SSH connections alive and switches
between them using a dedicated tmux server (your own tmux sessions are left
alone).

- Connecting runs SSH inside a tmux session and attaches the TUI to it.
- `Ctrl+]` detaches and returns to SSHerif while the connection keeps running.
- Type `exit` or `Ctrl+D` in the remote shell to end the connection.
- Press `s` to attach to, kill (`x`), or refresh (`r`) live sessions.
- Connecting to a server that already has sessions lets you pick one.
- Quitting asks whether to keep sessions running or kill them.

Set `settings.sessionMode` in the Settings screen (`S`) or config: `auto` uses
tmux when available, `tmux` requires it, and `single` always uses one foreground
session. Windows has no tmux, so `auto` behaves like `single` there.

## Availability checks

The status dot comes from a lightweight TCP dial to `host:port`, with
configurable timeout and concurrency. It does not follow `~/.ssh/config` aliases
or proxies yet, so use real hostnames for accurate status. Press `r` to refresh.

- `●` green: reachable
- `●` red: unreachable
- spinner: pending
- `○` gray: unknown

## Settings

Press `S` to change the session mode and the `ssh`/`tmux` executables. Blank
values look up the command in `PATH`; a path or `~/`/`$VAR` value is used
directly. Values apply immediately and are saved to the config.

## Development

```bash
make fmt
make vet
make test
make cross
```

`make cross` builds Linux amd64, macOS arm64/amd64, and Windows amd64 binaries.

## Releasing

Merge `develop` into `main` with a merge commit, then run the release workflow
manually from Woodpecker on `main`. The release workflow derives the next
version from Conventional Commits since the last tag, pushes the tag, and
publishes the cross-built archives and checksums to GitHub Releases. The first
release is `v1.0.0`.

The release step needs a Woodpecker secret named `github_token` with
`Contents: Read and write` access. Create it as a repository secret, and enable
the `manual` event; Woodpecker does not expose secrets to manual pipelines by
default. Because the repository is private, a classic token needs the `repo`
scope, and a fine-grained token must be granted access to this repository.

A release is created when the history since the last tag contains a `fix:`,
`feat:`, or breaking (`!`) commit. `docs:`, `ci:`, `test:`, `style:`, and
`chore:` commits do not trigger a release. Use `feat(help):` or `fix(help):` for
user-visible in-app help and legend changes.

Local builds derive their version from `git describe`; use `make build` or
`make run` if you want the version shown in-app.

## Demo and screenshots

`examples/demo/config.json` is a fictional config for exercising the UI without
real hosts. Servers on ports 2201-2205 show as green; ports 2291-2295 show as
red because nothing listens there.

Start throwaway listeners either locally:

```bash
python3 examples/demo/listen.py 2201 2202 2203 2204 2205
```

or in an isolated container:

```bash
docker compose -f examples/demo/docker-compose.yml up
```

Then run against the demo config:

```bash
./bin/ssherif --config examples/demo/config.json
```

![Root view of the demo config](docs/screenshots/root.png)

Stop the local script with `Ctrl+C` and the container with
`docker compose -f examples/demo/docker-compose.yml down`.

## License

SSHerif is licensed under the GNU General Public License v3.0. See
[`LICENSE`](LICENSE).
