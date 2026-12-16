# SSH Passphrase Prompt Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Show a popup whenever ssh (run by the app's git commands) needs a passphrase or host-key confirmation, optionally remember verified passphrases in memory until the app exits, and let the user forget them.

**Architecture:** The app binary doubles as `SSH_ASKPASS`. A helper mode (selected by env var, before Wails starts) forwards ssh's prompt over a private Unix socket to the running app. A new `internal/askpass` package owns the socket server, per-command tokens, prompt classification, passphrase verification and the in-memory passphrase cache. The app wires it into `internal/git.Runner` through a small hook and into the frontend through Wails events and bound methods.

**Tech Stack:** Go 1.26, Wails v2.17.3, `golang.org/x/crypto/ssh` (already in the module graph), React 19 + Fluent UI v9.

**Spec:** `docs/superpowers/specs/2026-12-16-ssh-passphrase-prompt-design.md`

## Global Constraints

- `docs/` is local-only (ignored through `.git/info/exclude`): never `git add` anything under `docs/`.
- Another session may be committing on this branch: before each commit, run `git status` and stage only this task's files by path (never `git add -A` / `git add .`).
- Env var names: `CONSEN_ASKPASS_SOCK`, `CONSEN_ASKPASS_TOKEN`. Also set `SSH_ASKPASS=<executable>`, `SSH_ASKPASS_REQUIRE=force`; on non-Windows set `DISPLAY` to a placeholder only if it is empty.
- **Change approved by the user on 2026-12-16 (replaces the keychain):** remembered passphrases live only in memory (`SessionCache`), keyed by absolute, cleaned key path, until the app exits. Nothing about passphrases is ever written to disk. The popup offers "Remember until the app closes"; a dialog lists remembered keys with Forget / Forget all.
- Tokens: random 32 bytes, one per git command, revoked when that git process exits.
- A passphrase is never logged, printed in progress output, or put in an error message.
- A passphrase is remembered only after `ssh.ParseRawPrivateKeyWithPassphrase` accepts it.
- Socket: Unix-domain socket inside a fresh `os.MkdirTemp` dir, mode 0700.
- Wails events: `askpass:prompt`, `askpass:cancel`.
- `GIT_ASKPASS` is not set. `GIT_TERMINAL_PROMPT=0` stays.

## Review Focus

1. **The same key prompted again after Forget**: after `ForgetPassphrase`, the next prompt for that key must show the popup again, not reuse a stale value. → Task 3 `TestServerForgetThenPromptAgain`.
2. **Operation cancelled from the progress dialog while a popup is open**: the popup must close (`askpass:cancel`), not linger as an orphan. → Task 3 `TestServerHelperDropEmitsCancel`.
3. **Key paths with spaces or quotes** in ssh's prompt: must still be classified as a passphrase prompt with the right path. → Task 1 `TestClassify` cases.
4. **Request with an unknown or revoked token** (stale helper, other process): no popup, no stored passphrase returned, helper exits 1. → Task 3 `TestServerRejectsRevokedToken`.
5. **User dismisses the popup with Esc or the backdrop**: behaves exactly like Cancel (operation cancelled), never like an empty answer. → Task 6 step "Dialog onClose = cancel" + manual check in Task 8.

---

## File Structure

- Create `internal/askpass/classify.go` — `Classify` (prompt kind + key path).
- Create `internal/askpass/verify.go` — `Verify` (passphrase check).
- Create `internal/askpass/store.go` — `SessionCache` (in-memory passphrases), `NormalizeKeyPath`.
- Create `internal/askpass/server.go` — socket server, tokens, prompt queue, answer handling.
- Create `internal/askpass/helper.go` — `HelperRequested`, `RunHelper`, wire format.
- Tests next to each: `classify_test.go`, `verify_test.go`, `store_test.go`, `server_test.go` (incl. `TestMain` helper trick + ssh-keygen integration).
- Modify `internal/git/runner.go` — askpass hook, opID in context, release after command.
- Modify `internal/git/remote.go` — `AuthHint` SSH text.
- Create `app_askpass.go` — server startup/shutdown, Wails UI adapter, bound methods.
- Modify `main.go` — helper mode first; `OnShutdown`.
- Modify `app.go` — `startup` starts askpass.
- Modify `app_remote.go` — `beginOp` puts opID in the context.
- Modify `frontend/src/api/index.ts`, `frontend/src/api/types.ts` — bindings, events, types.
- Create `frontend/src/features/askpass/AskpassHost.tsx`, `SavedPassphrases.tsx`, `askpass.css`.
- Modify `frontend/src/App.tsx` — mount `AskpassHost`; add the SSH passphrases button.

---

### Task 1: Prompt classification and passphrase verification

**Files:**
- Create: `internal/askpass/classify.go`, `internal/askpass/verify.go`
- Test: `internal/askpass/classify_test.go`, `internal/askpass/verify_test.go`

**Interfaces:**
- Produces:
  - `type Kind string` with consts `KindPassphrase Kind = "passphrase"`, `KindHostKey Kind = "hostkey"`, `KindGeneric Kind = "generic"`.
  - `func Classify(prompt string) (kind Kind, keyPath string)`
  - `type VerifyResult int` with consts `VerifyOK`, `VerifyWrong`, `VerifyUnknown`.
  - `func Verify(keyPath, passphrase string) VerifyResult`
  - `func Verifiable(keyPath string) bool` — true iff parsing with no passphrase returns `*ssh.PassphraseMissingError` (an encrypted key format x/crypto understands).

- [ ] **Step 1: Write failing tests**

`TestClassify` (table):
- `"Enter passphrase for key '/home/u/.ssh/id_ed25519': "` → `KindPassphrase`, `/home/u/.ssh/id_ed25519`
- `"Enter passphrase for key '/home/u/my keys/id rsa': "` → `KindPassphrase`, `/home/u/my keys/id rsa`
- `"Enter passphrase for key 'C:/Users/u/.ssh/it'\''s': "` style: a path containing `'` (prompt `"Enter passphrase for key '/tmp/it's': "`) → `KindPassphrase`, `/tmp/it's` (match up to the last `':`)
- `"Enter passphrase for \"/tmp/k\": "` (ssh-keygen style) → `KindPassphrase`, `/tmp/k`
- Multi-line host key text ending `"Are you sure you want to continue connecting (yes/no/[fingerprint])? "` → `KindHostKey`, `""`
- `"git@github.com's password: "` → `KindGeneric`, `""`
- `"Username for 'https://github.com': "` → `KindGeneric`, `""`

`TestVerify`: in `t.TempDir()`, run `ssh-keygen -q -t ed25519 -N secret -f enc` and `-N "" -f plain` (skip test if `ssh-keygen` not in PATH). Assert:
- `Verify(enc, "secret") == VerifyOK`
- `Verify(enc, "nope") == VerifyWrong`
- `Verify(dir+"/missing", "x") == VerifyUnknown`
- a file with garbage bytes → `VerifyUnknown`
- `Verifiable(enc) == true`, `Verifiable(plain) == false`, `Verifiable(garbage) == false`

- [ ] **Step 2: Run, expect FAIL** — `go test ./internal/askpass/ -run 'TestClassify|TestVerify'` → build errors (undefined).

- [ ] **Step 3: Implement.** `Classify`: passphrase regex `(?s)^Enter passphrase for (?:key '(.*)'|"(.*)"):\s*$`; host key = contains `continue connecting (yes/no`. `Verify`: read file; `ssh.ParseRawPrivateKeyWithPassphrase`; `errors.As(err, *x509.IncorrectPasswordError)` → `VerifyWrong`; nil → `VerifyOK`; anything else (read error, unsupported format, `ssh.PassphraseMissingError`) → `VerifyUnknown`.

- [ ] **Step 4: Run, expect PASS** — same command.

- [ ] **Step 5: Commit** — `git add internal/askpass/classify*.go internal/askpass/verify*.go && git commit -m "feat(askpass): classify ssh prompts and verify key passphrases"`

---

### Task 2: In-memory passphrase cache

(Originally a keychain store; replaced at the user's request by commit c331e54. This section describes the current target.)

**Files:**
- Create: `internal/askpass/store.go`
- Test: `internal/askpass/store_test.go`

**Interfaces:**
- Produces:
  - `var ErrNotFound = errors.New("askpass: not found")`
  - `type SessionCache struct` — zero value usable, mutex-guarded, never persisted.
  - `func (c *SessionCache) Get(keyPath string) (string, error)` — `ErrNotFound` if absent.
  - `func (c *SessionCache) Set(keyPath, pass string)`
  - `func (c *SessionCache) Delete(keyPath string)`
  - `func (c *SessionCache) List() []string` — remembered key paths, sorted, never nil.
  - `func (c *SessionCache) Clear()`
  - `func NormalizeKeyPath(p string) string` — all methods normalise their keyPath argument with it.

- [ ] **Step 1: Write failing tests** — `TestSessionCache`: Get on empty → `ErrNotFound`; `Set("/x/../y/k","p")` then `Get("/y/k")=="p"`; `List()` on empty is non-nil and len 0; after `Set("/b",..)`, `Set("/a",..)` → `List()==["/a","/b","/y/k"]` (FromSlash); `Delete("/a")` removes it; `Clear()` → `List()` empty. `TestNormalizeKeyPath` as before.
- [ ] **Step 2: Run, expect FAIL** for List/Clear — `go test ./internal/askpass/ -run 'TestSessionCache|TestNormalize'`.
- [ ] **Step 3: Implement** List/Clear.
- [ ] **Step 4: Run, expect PASS.**
- [ ] **Step 5: Commit** — `git add internal/askpass/store.go internal/askpass/store_test.go && git commit -m "feat(askpass): list and clear remembered passphrases"`

---

### Task 3: Socket server, tokens, helper

**Files:**
- Create: `internal/askpass/server.go`, `internal/askpass/helper.go`
- Test: `internal/askpass/server_test.go`

**Interfaces:**
- Consumes: Task 1 `Classify`, `Verify`, `Verifiable`; Task 2 `SessionCache`, `NormalizeKeyPath`, `ErrNotFound`.
- Produces:
  - `const EnvSock = "CONSEN_ASKPASS_SOCK"`, `EnvToken = "CONSEN_ASKPASS_TOKEN"`
  - `type Prompt struct { ID string \`json:"id"\`; Kind Kind \`json:"kind"\`; Text string \`json:"text"\`; KeyPath string \`json:"keyPath"\`; CanRemember bool \`json:"canRemember"\`; Verifiable bool \`json:"verifiable"\` }`
  - `type UI interface { Show(p Prompt); Cancel(id string) }`
  - `type Config struct { Executable string; Cache *SessionCache; UI UI; CancelOp func(opID string) }`
  - `func NewServer(cfg Config) (*Server, error)` — creates temp dir + socket, starts accept loop.
  - `func (s *Server) Issue(opID string) (env []string, release func())` — new token; returns the full env list from Global Constraints; `release` revokes the token (idempotent).
  - `var ErrWrongPassphrase = errors.New("wrong passphrase")`
  - `func (s *Server) Answer(id, answer string, remember, cancelled bool) error` — `ErrWrongPassphrase` keeps the prompt open; unknown id → error.
  - `func (s *Server) Close() error` — stops accepting, fails pending helpers, removes temp dir.
  - `func HelperRequested() bool` — `os.Getenv(EnvSock) != ""`
  - `func RunHelper(args []string, stdout io.Writer) int` — prompt = `args[0]` (or `""`); 0 on answer, 1 otherwise.
  - Wire format (one request per connection): helper writes one JSON line `{"token":..,"prompt":..}`; server writes one JSON line `{"ok":bool,"answer":string}`.

Server behaviour (from spec): token check first (bad → `{"ok":false}`, no UI); passphrase kind (key path normalised) with a cached passphrase that `Verify`s OK → answer silently; cached but not OK → `Cache.Delete`, then prompt; prompts queued FIFO, only one `UI.Show` outstanding; while waiting, a read on the conn returning EOF → `UI.Cancel(id)`, drop from queue, show next; `Answer` for passphrase kind: `VerifyWrong` → `ErrWrongPassphrase`; `VerifyOK` + remember → `Cache.Set`; `VerifyUnknown` → pass through, never cache; `cancelled` → helper gets `ok:false` and `CancelOp(opID)` if the token had an opID. `Verifiable = kind==passphrase && Verifiable(keyPath)`; `CanRemember = Verifiable`.

- [ ] **Step 1: Write failing tests** with a `fakeUI` (records Show/Cancel on channels), a real `&SessionCache{}`, and a real encrypted key from `ssh-keygen` (passphrase `secret`). Run the helper in-process: `go func(){ code = RunHelper([]string{prompt}, &buf) }()` with `t.Setenv` of the env from `Issue`.
  - `TestServerPromptAndRemember`: passphrase prompt → `Show` with `Kind==KindPassphrase`, `KeyPath==key`, `CanRemember==true`, `Verifiable==true`; `Answer(id,"nope",true,false)` → `ErrWrongPassphrase`, helper still waiting; `Answer(id,"secret",true,false)` → nil; helper exits 0, stdout `"secret\n"`; `Cache.Get(key)=="secret"`; `Cache.List()==[key]`.
  - `TestServerUsesRememberedSilently`: cache pre-filled with correct passphrase → helper prints it, `Show` never called.
  - `TestServerDropsStaleRemembered`: cache has `"old"` → `Show` called; cache entry for key gone.
  - `TestServerForgetThenPromptAgain`: remember `secret`, then `Cache.Delete(key)` → next helper for that key causes `Show` again.
  - `TestServerNoRememberNotCached`: `Answer(id,"secret",false,false)` → helper gets it; `Cache.List()` empty.
  - `TestServerCancelCancelsOp`: `Issue("op1")`; `Answer(id,"",false,true)` → helper exit 1; `CancelOp` got `"op1"`.
  - `TestServerHelperDropEmitsCancel`: connect raw, send request, close conn → `UI.Cancel(id)` received.
  - `TestServerRejectsRevokedToken`: `env, release := Issue("")`; `release()`; helper with that env → exit 1, `Show` never called.
  - `TestServerQueuesPrompts`: two helpers concurrently → exactly one `Show` until the first is answered, then the second.
  - `TestServerHostKeyAndGeneric`: host-key prompt `Show.Kind==KindHostKey`, `Answer(id,"yes",...)` → helper prints `yes`; generic prompt `CanRemember==false`.
  - `TestSSHKeygenEndToEnd` (skip if no `ssh-keygen`): `TestMain` runs `os.Exit(RunHelper(os.Args[1:], os.Stdout))` when `HelperRequested()`; server `Executable` = `os.Args[0]` (the test binary); fakeUI auto-answers `secret`; run `exec.Command("ssh-keygen","-y","-f",key)` with env from `Issue("")` and stdin `nil`; assert output equals the key's `.pub` first two fields.
- [ ] **Step 2: Run, expect FAIL** — `go test ./internal/askpass/ -run 'TestServer|TestSSHKeygen'`.
- [ ] **Step 3: Implement** `server.go` and `helper.go` per Interfaces. Prompt ids: random hex. Token map guarded by a mutex.
- [ ] **Step 4: Run, expect PASS** — `go test -race ./internal/askpass/`.
- [ ] **Step 5: Commit** — `git add internal/askpass/server*.go internal/askpass/helper.go && git commit -m "feat(askpass): socket server, per-command tokens and askpass helper"`

---

### Task 4: Runner hook, opID context, AuthHint text

**Files:**
- Modify: `internal/git/runner.go` (`command`, `Run`, `RunStream`)
- Modify: `internal/git/remote.go:323-332` (`AuthHint`)
- Test: `internal/git/runner_test.go`, `internal/git/remote_test.go:221-228`

**Interfaces:**
- Produces:
  - `var AskpassEnv func(opID string) (env []string, release func())` — nil by default (tests, CLI).
  - `func WithOpID(ctx context.Context, opID string) context.Context`
  - `func OpIDFrom(ctx context.Context) string`
  - `command` returns `(cmd *exec.Cmd, release func(), err error)`; `Run`/`RunStream` call `release()` after `Wait`/`Run` returns (also on start failure).

- [ ] **Step 1: Write failing tests** in `runner_test.go`:
  - `TestAskpassEnvHook`: set `AskpassEnv` (restore with `t.Cleanup`) to return `["ASKPASS_PROBE=yes"]` and count `release` calls and record `opID`; `r.RunString(WithOpID(ctx,"op7"), "-c", "alias.pe=!printenv ASKPASS_PROBE", "pe")` → `"yes"`; recorded opID `"op7"`; release count 1. Same via `RunStream` → release count 2.
  - `TestAuthHint` update: SSH text no longer contains `ssh-add`; still contains `credential helper`.
- [ ] **Step 2: Run, expect FAIL** — `go test ./internal/git/ -run 'TestAskpassEnvHook|TestAuthHint'`.
- [ ] **Step 3: Implement.** Hook env appended after existing env. New SSH sentence in `AuthHint`: `"For SSH, make sure the public key is added to your account on the server."`
- [ ] **Step 4: Run, expect PASS** — `go test ./internal/git/`.
- [ ] **Step 5: Commit** — `git add internal/git/runner.go internal/git/runner_test.go internal/git/remote.go internal/git/remote_test.go && git commit -m "feat(git): askpass env hook with per-command release and opID context"`

---

### Task 5: App wiring (Go)

**Files:**
- Create: `app_askpass.go`
- Modify: `main.go`, `app.go` (`startup`), `app_remote.go` (`beginOp`)

**Interfaces:**
- Consumes: Task 3 `NewServer`, `Config`, `Server.Issue/Answer/Close`, `HelperRequested`, `RunHelper`, `Prompt`; Task 2 `SessionCache` (`List`, `Delete`, `Clear`); Task 4 `git.AskpassEnv`, `git.WithOpID`.
- Produces (bound to frontend):
  - `func (a *App) AnswerPrompt(id, answer string, remember, cancelled bool) error` — returns `"wrong passphrase"` text on `ErrWrongPassphrase`.
  - `func (a *App) ListSavedPassphrases() []string` — `cache.List()`.
  - `func (a *App) ForgetPassphrase(keyPath string)` — `cache.Delete`.
  - `func (a *App) ForgetAllPassphrases()` — `cache.Clear()`.
  - Events: `askpass:prompt` payload = `askpass.Prompt`; `askpass:cancel` payload = `{ "id": string }`.

- [ ] **Step 1:** `main.go`: first statement of `main()` is `if askpass.HelperRequested() { os.Exit(askpass.RunHelper(os.Args[1:], os.Stdout)) }`; add `OnShutdown: app.shutdown` to options.
- [ ] **Step 2:** `app_askpass.go`: `startAskpass()` called from `startup` — `exe, _ := os.Executable()`; `NewServer` with `Cache: a.passCache` (a `*askpass.SessionCache` field on `App`), a UI adapter that `runtime.EventsEmit`s the two events, and `CancelOp: a.CancelOperation`; on success set `git.AskpassEnv = srv.Issue`; on error log and leave the hook nil (old behaviour). `shutdown(ctx)` calls `srv.Close()`.
- [ ] **Step 3:** `app_remote.go` `beginOp`: `ctx = git.WithOpID(ctx, opID)` right after `WithCancel`.
- [ ] **Step 4: Verify** — `go vet ./... && go test ./...` → all PASS; `wails build` (or `scripts/build.sh`) succeeds and regenerates `frontend/wailsjs` bindings.
- [ ] **Step 5: Commit** — `git add main.go app.go app_remote.go app_askpass.go && git commit -m "feat: wire askpass server into the app"` (also add regenerated `frontend/wailsjs` files if they are tracked).

---

### Task 6: Frontend prompt popup

**Files:**
- Modify: `frontend/src/api/types.ts`, `frontend/src/api/index.ts`
- Create: `frontend/src/features/askpass/AskpassHost.tsx`, `frontend/src/features/askpass/askpass.css`
- Modify: `frontend/src/App.tsx` (`Shell`: render `<AskpassHost />` next to `<Toaster>`)

**Interfaces:**
- Consumes: Task 5 bound methods and events.
- Produces:
  - `types.ts`: `export interface AskpassPrompt { id: string; kind: 'passphrase' | 'hostkey' | 'generic'; text: string; keyPath: string; canRemember: boolean; verifiable: boolean }`
  - `api`: `answerPrompt(id, answer, remember, cancelled): Promise<void>`, `listSavedPassphrases(): Promise<string[]>`, `forgetPassphrase(path): Promise<void>`, `forgetAllPassphrases(): Promise<void>`
  - `onAskpassPrompt(cb: (p: AskpassPrompt) => void): () => void`, `onAskpassCancel(cb: (id: string) => void): () => void` (same pattern as `onProgress`).

- [ ] **Step 1:** Add types and api wrappers.
- [ ] **Step 2:** `AskpassHost`: queue of prompts in state; shows the head with the shared `Dialog`:
  - passphrase: title `SSH key passphrase`, text `Passphrase for key <keyPath>`, password `Input` (autoFocus, Enter submits), `Checkbox` "Remember until the app closes" only if `canRemember`; if `!verifiable` show the note `Cannot verify this key; it won't be remembered.`; OK / Cancel; on `answerPrompt` rejection show the message inline (`MessageBar intent="error"`), clear the input, keep the dialog.
  - hostkey: title `Unknown host`, `text` in a `<pre>`, buttons Trust (answers `yes`) / Cancel.
  - generic: title `Authentication`, `text`, `Input` (type password if text matches `/password|passphrase/i`), OK / Cancel.
  - `Dialog onClose` (Esc/backdrop) = Cancel → `answerPrompt(id, '', false, true)`.
  - `onAskpassCancel(id)` removes that prompt from the queue without answering.
- [ ] **Step 3: Verify** — `cd frontend && npm run build` → no TypeScript errors.
- [ ] **Step 4: Commit** — `git add frontend/src/api/types.ts frontend/src/api/index.ts frontend/src/features/askpass/AskpassHost.tsx frontend/src/features/askpass/askpass.css frontend/src/App.tsx && git commit -m "feat(ui): askpass popup for ssh passphrase and host key prompts"`

---

### Task 7: Saved passphrases dialog

**Files:**
- Create: `frontend/src/features/askpass/SavedPassphrases.tsx`
- Modify: `frontend/src/App.tsx` (`Welcome`: next to `<AboutButton />` in `.welcome-about`; `Main`: just before `<AboutButton />` in the toolbar)

**Interfaces:**
- Consumes: Task 6 api wrappers.
- Produces: `export function SavedPassphrasesButton()` — subtle icon button (`KeyRegular`, tooltip `Remembered SSH passphrases…`) that opens the dialog.

- [ ] **Step 1:** Dialog title `Remembered SSH passphrases`, caption `Kept in memory until the app closes.`; loads `listSavedPassphrases()` on open; each row: key path + `Forget` button (calls `forgetPassphrase`, reloads); footer: `Forget all` (disabled when empty) and `Close`; empty state text `No passphrases are remembered.`; errors via `notify(..., 'error')` from `useRepo`.
- [ ] **Step 2:** Mount the button in both places.
- [ ] **Step 3: Verify** — `cd frontend && npm run build` → no errors.
- [ ] **Step 4: Commit** — `git add frontend/src/features/askpass/SavedPassphrases.tsx frontend/src/App.tsx && git commit -m "feat(ui): list and forget saved SSH passphrases"`

---

### Task 8: Manual end-to-end check (Linux)

- [ ] **Step 1:** Create a passphrase key: `ssh-keygen -t ed25519 -N test123 -f ~/.ssh/consen_test` and add `consen_test.pub` to the GitHub account (user does this).
- [ ] **Step 2:** `scripts/dev.sh`; clone `git@github.com:hugdx/consen-scribble.git` into a temp dir with SSH key `~/.ssh/consen_test`. Expect: popup; wrong passphrase → inline error; correct + Remember → clone succeeds.
- [ ] **Step 3:** In the cloned repo, Fetch → no popup (remembered). Open `Remembered SSH passphrases…` → key listed → Forget → Fetch → popup again. Restart the app → Fetch → popup again (nothing persisted).
- [ ] **Step 4:** Fetch, press Esc on the popup → operation reported as cancelled; progress dialog closes cleanly.
- [ ] **Step 5:** In that clone, point ssh at an empty known_hosts without touching the user's: `git config core.sshCommand "ssh -i ~/.ssh/consen_test -o IdentitiesOnly=yes -o UserKnownHostsFile=<scratch>/kh"` → Fetch → host-key popup showing `SHA256:+DiY3wvvV6TuJJhbpZisF/zLDA0zPMSvHdkr4UvCOqU` → Trust → continues.
- [ ] **Step 6:** Report results; note Windows and macOS are untested (spec: verify the GUI-subsystem helper on Windows first; fallback `consen-askpass.exe`).
