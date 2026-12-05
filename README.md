# SSHerif

A keyboard-driven SSH bookmark TUI built with Go and Bubble Tea. Browse nested
groups, search across all servers, filter by tags, check reachability, manage
bookmarks in-app, and land directly in a real interactive SSH session.

## Requirements

- Go **1.26+** (Bubble Tea v2 requires Go 1.26)
- An OpenSSH-compatible client. The executable can be overridden with
  `settings.sshBinary` or from the in-app Settings screen (`S`).
- Optional: an OS keychain / Secret Service provider for password auth
- Optional: `tmux` for persistent, switchable live sessions. The executable can
  be overridden with `settings.tmuxBinary`. Without tmux, `auto` session mode
  runs a single foreground SSH session and there is no detach key.

## Build and run

```bash
make build
./bin/ssherif
```

Or:

```bash
go run .
```

Choose a config file explicitly:

```bash
./bin/ssherif --config ./examples/config.json
```

Config path resolution order:

1. `--config <path>`
2. `SSHERIF_CONFIG`
3. `os.UserConfigDir()/ssherif/config.json`

Typical defaults:

- Linux: `~/.config/ssherif/config.json`
- macOS: `~/Library/Application Support/ssherif/config.json`
- Windows: `%AppData%\ssherif\config.json`

The config is created automatically on first run. If a config from the old
`ys-ssh` location exists, it is migrated to the new path automatically.

## Keys

| Key | Action |
| --- | --- |
| `↑` / `k`, `↓` / `j` | Move |
| `PgUp` / `PgDn` | Move one page through long lists |
| `Enter` | Open group or connect |
| `→` / `l` | Open group (servers require `Enter`) |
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
| `Ctrl+]` | Detach a live session (keeps it running); `exit`/`Ctrl+D` disconnects and ends it |
| `?` | Manual and key reference |
| `q` / `Ctrl+C` | Quit |
| Mouse click | Select a row; click the selected row to open/connect |
| Mouse wheel | Move through lists |

Confirmation dialogs use `↑`/`↓` (or `j`/`k`) to choose an option, `Enter` to
confirm, and `Esc` to cancel. The `?` manual scrolls with `↑`/`↓` (or `j`/`k`)
and `PgUp`/`PgDn`.

Mouse capture is always on. Hold `Shift` while dragging to use your terminal's
native text selection (support varies by terminal). Clicks work across the
browse list, tag/key/host/group/credential pickers, credential screen, form
fields, the password prompt, and confirmation dialog options.

Search matches display name, host, username, description, tags, group names,
group tags, and saved credential names/usernames. Group tags are inherited by every server beneath them. Prefix a
search with `#` to search tags only, e.g. `#prod`; multiple terms are ANDed, so
`#prod web` matches servers tagged with both. Selected tags use AND semantics.
Search and tag filtering both work across the entire tree.

## Custom SSH and tmux binaries

SSHerif resolves the executable the same way for both `sshBinary` and
`tmuxBinary`:

- Blank (the default) looks up `ssh` or `tmux` in `PATH`.
- A bare name such as `ssh-wrapper` is also looked up in `PATH`.
- A path containing a separator, `~`, or `$VAR` is expanded and used directly:
  `/usr/bin/ssh`, `~/bin/ssh`, `$HOME/bin/ssh`, or `./tools/ssh`.
- Relative paths are resolved against the config file's directory.

Press `S` to edit both values in-app; changes apply immediately and are saved to
the config. You can also edit them directly:

```json
"sshBinary": "/usr/local/bin/ssh",
"tmuxBinary": "/opt/homebrew/bin/tmux"
```

Only a single executable is accepted. Extra arguments are not supported; put
SSH options in `~/.ssh/config` instead. The executable must be
OpenSSH-compatible because SSHerif passes flags such as `-p`, `-i`, and
`-o IdentitiesOnly=yes`.

## Adding and moving servers

Press `a` to add a server. The form's **Group** field defaults to the location you
are viewing, including the top level; focus it and press `Enter` to choose the
top level or a different existing group. Create new groups with `g`.

To move a server, press `e` on it, change the **Group** field, and save with
`Ctrl+S`. The move happens only on save; `Esc` on an unchanged form closes it,
but if you have unsaved changes SSHerif asks whether to save, keep editing, or
discard. SSHerif keeps you in the group you were browsing and reports the
destination in the status row.

## Config schema

The config is recursive JSON: groups contain servers and optional nested
subgroups. Servers can also live at the top level, outside any group, in a
top-level `servers` array.

```json
{
  "version": 1,
  "settings": {
    "probeMode": "tcp",
    "probeTimeoutMs": 1500,
    "probeConcurrency": 8,
    "sessionMode": "auto",
    "sessionSocket": "ssherif",
    "sshBinary": "ssh",
    "tmuxBinary": "tmux"
  },
  "servers": [
    {
      "id": "bastion",
      "displayName": "bastion",
      "host": "bastion.example.com",
      "port": 22,
      "username": "deploy",
      "description": "Reachable without a group",
      "tags": ["bastion"]
    }
  ],
  "groups": [
    {
      "id": "production",
      "name": "Production",
      "tags": ["prod"],
      "servers": [
        {
          "id": "prod-web-01",
          "displayName": "web-01",
          "host": "10.0.1.10",
          "port": 22,
          "username": "deploy",
          "keyPath": "~/.ssh/prod_ed25519",
          "description": "Primary web node",
          "tags": ["web", "prod"]
        }
      ],
      "subgroups": [
        {
          "id": "production-databases",
          "name": "Databases",
          "tags": ["db"],
          "servers": [
            {
              "id": "prod-db-01",
              "displayName": "db-primary",
              "host": "db1.internal.example.com",
              "port": 2222,
              "username": "dba",
              "passwordRef": "server/prod-db-01",
              "description": "Postgres primary",
              "tags": ["db", "prod"]
            }
          ]
        }
      ]
    }
  ]
}
```

A complete example is in [`examples/config.json`](examples/config.json).

Rules:

- IDs are auto-generated by the TUI and are immutable.
- Group and server IDs must be unique across the config.
- Servers may be defined at the top level (`servers`) or inside a group.
- `displayName` and `host` are required for servers.
- `port` defaults to `22`.
- `username` may be blank to rely on `~/.ssh/config` or the current OS user.
- `keyPath` supports `~/`, environment variables, and paths relative to the
  config file.
- `tags` are optional on servers and groups. Group tags are inherited by
  nested servers, so tagging a group `aws` makes every server beneath it match
  an `aws` search or tag filter.
- `sshBinary` and `tmuxBinary` are optional; blank means look up `ssh` / `tmux`
  in `PATH`. See [Custom SSH and tmux binaries](#custom-ssh-and-tmux-binaries).
- No raw passwords are ever stored in JSON.

## Importing hosts you have used before

Press `i` to scan local OpenSSH files for hosts to import. SSHerif reads:

- `~/.ssh/known_hosts` — plaintext entries only. OpenSSH hashes entries by
  default on many systems; hashed entries cannot be reversed and are skipped.
- `~/.ssh/config` — the first concrete alias of each `Host` block, plus its
  `HostName`, `User`, and `Port`.

Press `/` to search by name, then type to filter the list. Use `↑`/`↓` (or
`j`/`k`) to move, `space` to toggle, `enter` to import, and `esc` to cancel.
While searching, `tab` toggles the highlighted host and `esc` clears the
search. With nothing selected, `enter` imports the highlighted host. Hosts
already present with the same host and port are hidden, and the subtitle
reports how many were skipped.

Imported servers go into the open group. At the root, SSHerif reuses or creates
an `Imported` group. SSH config aliases are stored as the alias so existing ssh
config behavior (ProxyJump, IdentityFile, etc.) keeps working; status probes
for aliases follow the same DNS limitation described below.

## Choosing authentication

The add/edit server form has an **Auth** field. Use `←`/`→` (or `space`) to
cycle the mode; the form shows only the fields that mode needs.

- **SSH config/agent** — no SSHerif credentials. Uses `~/.ssh/config`,
  `ssh-agent`, and your default identities.
- **Key file** — passes `-i <keyPath> -o IdentitiesOnly=yes`, so only that key
  is offered. Passphrase-protected keys should be loaded in `ssh-agent`.
- **Password** — type the account password directly in the form, under
  Username; it is stored in the OS keychain. This is the SSH login password,
  not a key passphrase. Leave the password blank to save the username and let
  ssh prompt for the password at login; you can store it later with `p`.
- **Key + password** — offers the key first, then falls back to the keychain
  password entered in the form.
- **Saved credential** — uses a named username/password pair from the credential
  store. The credential supplies the login username.
- **Key + saved credential** — offers the key first, then the saved
  credential's password.

For the per-server password modes SSHerif manages the keychain reference
automatically (`server/<id>` for new servers) and never shows it in the form.
Existing custom references are preserved when editing. When a password is
already stored, the Password field shows `***** already set — type to replace`;
leave it blank to keep the existing secret. You can still rotate a password
later with `p`.

## Key path helpers

In the server form, the key path field autocompletes from candidate private
keys in `~/.ssh`. Type a prefix such as `~/.ssh/id_` and press `Tab` to accept
the completion.

Press `Ctrl+O` while the key path field is focused to open a picker listing the
candidate keys in `~/.ssh`. Public keys, `config`, `known_hosts`,
`authorized_keys`, backups, and hidden files are excluded. The picker stores
paths in portable `~/.ssh/...` form.

You can still type any absolute or relative key path manually.

## Saved credentials

A saved credential is a named username/password pair you can reuse across many
servers. Update the password once and every server using that credential picks
up the change.

Press `C` to open the credential screen:

- `a` — add a named credential (name + username, then password)
- `e` / `Enter` — edit the name or username
- `p` — rotate the stored password
- `d` — delete it (blocked while any server still uses it)

In the server form, choose **Saved credential** or **Key + saved credential**,
then focus the **Credential** field and press `Enter` to pick one. The picker can
also create a new credential (`n`). When a saved credential is selected, the
credential's username always wins over the server's Username field, so the
username field is hidden.

Credentials live in the config as `credentials`, with only a keychain reference:

```json
"credentials": [
  {
    "id": "prod-admin",
    "name": "Prod Admin",
    "username": "deploy",
    "passwordRef": "credential/prod-admin"
  }
]
```

Servers reference one with `"credentialId": "prod-admin"`. Existing per-server
`passwordRef` entries keep working and are independent of saved credentials.
The CLI secret commands accept credential refs too, e.g.
`ssherif secret set credential/prod-admin`.

## Password authentication

`passwordRef` is a reference to a secret in the OS keychain. The JSON never
contains the password.

Manage secrets from the CLI:

```bash
ssherif secret set server/prod-db-01
ssherif secret check server/prod-db-01
ssherif secret delete server/prod-db-01
```

Or press `p` on a server in the TUI. If the server has no `passwordRef`, SSHerif
assigns `server/<id>` and saves it before prompting.

When connecting, SSHerif runs the real `ssh` binary with:

- `SSH_ASKPASS` pointing at the SSHerif executable
- `SSH_ASKPASS_REQUIRE=force`
- a secret reference in the environment

The helper mode looks up the secret and prints it only to ssh; it never places
the secret in argv or logs. If no secret is stored for a server's reference,
SSHerif runs ssh without askpass and ssh prompts for the password at login.

Notes:

- Linux needs a Secret Service provider (GNOME Keyring, KWallet via
  `gnome-keyring`, etc.).
- macOS uses Keychain.
- Windows uses Credential Manager. Windows OpenSSH askpass support varies by
  version; key/agent auth works regardless.
- Key-based auth uses `-i <keyPath> -o IdentitiesOnly=yes`. Agent/default auth
  is used when no key or password reference is configured.
- `passwordRef` is the SSH account password, not a key passphrase. Load
  passphrase-protected keys into `ssh-agent` instead.
- Servers can live at the top level or inside groups. The add/edit form's Group
  field offers the top level plus every existing group.

## Live sessions and switching

SSHerif can keep several SSH connections alive at once and switch between them.
It uses tmux as the terminal multiplexer, running a dedicated tmux server on the
socket named by `settings.sessionSocket` (default `ssherif`). Your own tmux
sessions are not touched. Set `settings.tmuxBinary` (or use `S`) if tmux is not
in `PATH`.

- Connect as usual with `enter`. The SSH process runs inside a tmux session and
  the TUI becomes a client of it. While attached, a status row reads
  `SSHerif · tmux session` and shows the detach key, and the terminal title
  becomes `SSHerif · tmux · <server>`.
- Press `Ctrl+]` (or the usual tmux `Ctrl+b d`) to **detach**: you return to
  SSHerif and the connection keeps running. This key is bound only on
  SSHerif's dedicated tmux socket.
- To **end** the connection, type `exit` (or `Ctrl+D`) in the remote shell. The
  SSH process exits and the session ends, just like closing ssh.
- Press `s` to open the **Sessions** screen. `enter` attaches the selected
  session, `x` asks before **killing** it (force-terminating the connection
  without logging out), `r` refreshes, `q` starts the normal quit flow, and
  `esc` goes back.
- Pressing `enter` on a server that already has live sessions opens a picker:
  choose which live session to attach (newest first) or start a new one.
- Quitting SSHerif while sessions are running asks whether to keep them
  running, kill them all, or stay.

`settings.sessionMode` controls the behavior. You can change it in the Settings
screen (`S`, **Use tmux**) or directly in the config:

- `auto` (default) — use tmux when it is installed, otherwise fall back to
  running a single foreground SSH session as before.
- `tmux` — require tmux. Connecting and the Sessions screen report an error if
  tmux is missing.
- `single` — always use the original single-session behavior.

Windows has no tmux; `auto` therefore behaves like `single` there. Sessions
persist across SSHerif restarts until they are killed or the machine reboots.
Askpass environment variables are passed into each new tmux session, so
password-based servers keep working.

## Availability checks

The status dot is based on a lightweight TCP dial to `host:port`, with a
configurable timeout/concurrency. It does not parse `~/.ssh/config` aliases or
proxies yet; if you use an SSH config alias, use the real hostname for status
checks or ignore the indicator.

- `●` green: reachable
- `●` red: unreachable
- spinner: pending
- `○` gray: unknown

Press `r` to refresh visible servers.

## Development

```bash
make fmt
make vet
make test
make cross
```

`make cross` builds Linux amd64, macOS arm64/amd64, and Windows amd64 binaries.

## License

SSHerif is licensed under the GNU General Public License v3.0. See
[`LICENSE`](LICENSE).
