# SSH passphrase prompt — design

Date: 2026-12-16 · Status: approved; storage amended 2026-12-16 (in-memory only, see Change log)

## Change log

- 2026-12-16: at the user's request, remembered passphrases are kept **in memory only** until the app exits (no OS keychain, no index file, nothing on disk). Popup checkbox becomes "Remember until the app closes"; the Forget dialog lists the in-memory entries. Sections below marked *(superseded)* describe the original keychain design.

## Intent

Remote operations (clone, fetch, pull, push) fail today when the SSH private key
has a passphrase: every git child runs with `GIT_TERMINAL_PROMPT=0` and no TTY, so
ssh cannot ask, and the app only shows a "use ssh-add" hint
(`internal/git/remote.go` `AuthHint`). Clone stores the chosen key in the new
repo's `core.sshCommand`, so later fetch/pull/push need the passphrase too.

The user wants: a popup whenever ssh needs a passphrase, in any operation; an
option to remember it, stored only once it is known to be correct; and a way to
forget stored passphrases.

## Goals

- Popup for ssh passphrase prompts during any git command the app runs.
- "Remember passphrase" checkbox; stored in the OS keychain only when verified correct.
- A place to list and forget remembered passphrases.
- A stored passphrase that stops working (key changed) is dropped and the user is asked again.
- Same popup answers ssh's first-connection host-key question (yes/no), which
  today fails with "Host key verification failed".

## Non-goals

- Storing HTTPS credentials (Git Credential Manager already covers that).
- Managing ssh-agent, generating keys, editing `~/.ssh/config`.

## Anti-goals

- Never write a passphrase to disk in plain text, logs, progress output or error messages.
- Never store a passphrase that has not been verified.
- Never hand a passphrase to a process that is not running under one of the app's
  own git commands.

## Approaches considered

Storage (user picked **1**, later replaced by in-memory only — see Change log):

1. **OS keychain** via `github.com/zalando/go-keyring`: macOS Keychain, Windows
   Credential Manager, Linux Secret Service (GNOME Keyring / KWallet). Survives
   restarts; forget = delete entry. Linux without Secret Service: hide "Remember".
2. ssh-agent (`ssh-add`): no secret held by the app, but lost at logout; agent is
   often unavailable on Windows and to GUI-launched apps on Linux.
3. Encrypted file in the config dir: the decryption key must also live on the
   machine, so it is barely better than plain text.

Prompt mechanism (one sensible way): the app sets itself as `SSH_ASKPASS`.
Alternatives rejected: a separate helper binary everywhere (extra packaging on 3
OSes; kept only as the Windows fallback below); driving ssh through a
pseudo-terminal (no PTY on Windows, fragile parsing).

## Design

### Askpass helper (self-exec)

- At startup the app creates a private socket: a Unix-domain socket inside a fresh
  `os.MkdirTemp` directory with mode 0700 (Unix sockets work on Windows 10 1803+).
- *(Builder-check call)* Tokens are **per git command**, not per app: `Runner.command`
  gets a fresh random 32-byte token from the askpass server, bound to the
  operation's opID (or none for short commands), and the token is revoked when
  that git process exits. So only processes started under a running git command
  (ssh, but also hooks, filters, `core.sshCommand`) can get a remembered
  passphrase silently. Accepted trade-off: those run as the user and, on Linux and
  Windows, could already read an unlocked keychain entry directly. No OS peer
  checks (SO_PEERCRED etc.).
- `Runner.command` adds to every git child's environment:
  `SSH_ASKPASS=<os.Executable()>`, `SSH_ASKPASS_REQUIRE=force` (OpenSSH ≥ 8.4),
  `CONSEN_ASKPASS_SOCK=<socket path>`, `CONSEN_ASKPASS_TOKEN=<per-command token>`.
  On non-Windows, set `DISPLAY` to a placeholder if empty, for older OpenSSH that
  ignores `SSH_ASKPASS_REQUIRE`. The hook is a package-level setting in
  `internal/git` that the app sets once at startup; tests leave it unset.
- At the very start of `main()` (before Wails starts), if `CONSEN_ASKPASS_SOCK` is
  set, the process runs as the helper: connects, sends token + prompt (`os.Args[1]`),
  waits for the reply, prints the answer on stdout and exits 0; on cancel or any
  error it exits 1.
- *(Builder-check call)* **Cancel in a popup cancels the whole operation**, like the
  Cancel button in the progress dialog. Exiting 1 alone would only make ssh skip
  that key and try others, possibly failing later with "Permission denied". The
  token carries the opID from `beginOp`; on Cancel the server calls that
  operation's cancel func and tells the helper to exit 1. Prompts from commands
  without an opID just exit 1.
- `GIT_ASKPASS` is not set; git falls back to `SSH_ASKPASS` for HTTPS username or
  password prompts. Those show as a generic prompt (below) with no "Remember".

### Server side (Go)

- New package `internal/askpass`: socket server, request/response framing, token
  issue/revoke, prompt classification, passphrase verification, keychain access and
  the index of remembered keys.
- Prompt classification from the prompt text:
  - `Enter passphrase for key '<path>':` → **passphrase** prompt for `<path>`.
  - `... continue connecting (yes/no/[fingerprint])?` → **host key** prompt; the
    popup shows ssh's text (host, key type, fingerprint) with Trust / Cancel;
    Trust replies `yes`.
  - anything else → **generic** prompt: text field (masked if the prompt contains
    "password" or "passphrase"), no Remember.
- Passphrase prompt flow:
  1. If a passphrase for `<path>` is in the keychain, read the key file and verify
     it with `golang.org/x/crypto/ssh.ParseRawPrivateKeyWithPassphrase`. If it
     works, reply without showing anything. If not, delete it from keychain and
     index, then continue to 2.
  2. Emit a Wails event `askpass:prompt` {id, kind, prompt, keyPath, canRemember}.
     The frontend answers via a bound method `AnswerPrompt(id, answer, remember, cancelled)`.
  3. Verify the typed passphrase the same way. Wrong → return an error to the
     popup ("Wrong passphrase"), keep it open, do not pass it to ssh.
     Right → reply to the helper; if `remember`, store it.
  4. If the key cannot be parsed for verification (format x/crypto does not
     support), pass the answer to ssh unverified and never store it; the popup
     says "Cannot verify this key; it won't be remembered."
- Concurrent prompts are queued: one popup at a time, in arrival order.
- If the helper's connection drops while its popup is open (operation cancelled,
  ssh killed), emit `askpass:cancel` {id} so the frontend closes that popup.
- No timeout on a waiting prompt.

### Keychain *(superseded by Change log: in-memory `SessionCache` with Get/Set/Delete/List/Clear; bound methods unchanged in name)*

- Service name `consen-scribble-ssh`, account = absolute, cleaned key path.
- Keychain APIs cannot enumerate, so `<UserConfigDir>/gitext/ssh-passphrases.json`
  holds the list of key paths that have a stored passphrase (paths only, no secrets).
- `canRemember` is false when the keychain is unavailable (probe at startup, or
  on the first failed store).
- Bound methods: `ListSavedPassphrases() []string`, `ForgetPassphrase(path)`,
  `ForgetAllPassphrases()`.

### Frontend

- `AskpassHost`, mounted once at the app root, listens to `askpass:prompt` and
  `askpass:cancel` and shows one `Dialog` at a time:
  - Passphrase: "Passphrase for key `<path>`", password input, "Remember
    passphrase" checkbox (hidden if `!canRemember`), OK / Cancel; inline error on
    wrong passphrase.
  - Host key: ssh's text in monospace, Trust / Cancel.
  - Generic: prompt text, input, OK / Cancel.
- "SSH passphrases…" dialog: list of remembered key paths, Forget on each, plus
  Forget all. Opened from a key-icon button next to the About button (toolbar and
  welcome screen).
- Update `AuthHint` so it no longer tells SSH users to run ssh-add.

## Calls left to the builder

- Wire format over the socket (e.g. length-prefixed JSON).
- Exact keychain probe strategy.
- Whether helper mode lives in `main.go` or an `init()` in its own file, as long as
  it runs before Wails or GTK initialise.
- Must verify on Windows first: a GUI-subsystem binary started by ssh as askpass
  can write to the inherited stdout pipe. *(Builder-check call)* If it cannot, the
  fallback is a tiny console helper `consen-askpass.exe` (same helper code, built
  by `scripts/build.ps1` and the release CI, shipped next to the app exe), with
  `SSH_ASKPASS` pointing at it on Windows only.

## Testing

- Unit: prompt classification; token issue/revoke and rejection; verification with
  encrypted and unencrypted test keys (generated with `ssh-keygen` in a temp dir);
  index file add/remove; keychain behind an interface with a fake in tests.
- Integration (Linux CI): run the helper binary against the socket server with a
  scripted answer; prove ssh's end-to-end prompt path with
  `ssh-keygen -y -f <encrypted key>` under `SSH_ASKPASS_REQUIRE=force`.
