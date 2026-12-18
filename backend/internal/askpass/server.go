package askpass

import (
	"bufio"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

// Prompt is one question shown to the user.
type Prompt struct {
	ID          string `json:"id"`
	Kind        Kind   `json:"kind"`
	Text        string `json:"text"`
	KeyPath     string `json:"keyPath"`
	CanRemember bool   `json:"canRemember"`
	Verifiable  bool   `json:"verifiable"`
}

// UI displays prompts. At most one prompt is shown at a time; Cancel closes
// a prompt whose helper went away.
type UI interface {
	Show(p Prompt)
	Cancel(id string)
}

// Config configures a Server.
type Config struct {
	// Executable is the program ssh runs as SSH_ASKPASS.
	Executable string
	Cache      *SessionCache
	UI         UI
	// CancelOp, if set, is called when the user cancels a prompt that
	// belongs to a command issued with a non-empty opID.
	CancelOp func(opID string)
}

// ErrWrongPassphrase is returned by Answer when the passphrase does not
// decrypt the key; the prompt stays open.
var ErrWrongPassphrase = errors.New("wrong passphrase")

var errUnknownPrompt = errors.New("askpass: unknown prompt")

// VerifyHook is the key check the server uses; tests replace it.
var VerifyHook = Verify

// requestTimeout bounds how long a client may take to send its request.
const requestTimeout = 10 * time.Second

type pending struct {
	prompt Prompt
	opID   string
	token  string
	reply  chan response // buffered(1); receives exactly one value
}

// Server answers askpass helpers over a private Unix socket.
type Server struct {
	cfg  Config
	dir  string
	sock string
	ln   net.Listener

	mu      sync.Mutex
	closed  bool
	tokens  map[string]string // token -> opID
	quiet   map[string]bool   // tokens that never prompt the user
	pending map[string]*pending
	queue   []*pending // queue[0] is the prompt currently shown
}

// NewServer creates the socket in a fresh private temp dir and starts
// accepting helper connections.
func NewServer(cfg Config) (*Server, error) {
	dir, err := os.MkdirTemp("", "consen-askpass-")
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	sock := filepath.Join(dir, "s.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	s := &Server{
		cfg: cfg, dir: dir, sock: sock, ln: ln,
		tokens:  map[string]string{},
		quiet:   map[string]bool{},
		pending: map[string]*pending{},
	}
	go s.acceptLoop()
	return s, nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b) // never returns an error
	return hex.EncodeToString(b)
}

// Issue creates a token for one git command and returns the environment to
// add to it. release revokes the token; it is safe to call more than once.
func (s *Server) Issue(opID string) (env []string, release func()) {
	return s.issue(opID, false)
}

// IssueQuiet is Issue for a command that must never interrupt the user (a
// background fetch): a remembered passphrase that still verifies is answered,
// every other request is refused without showing anything.
func (s *Server) IssueQuiet(opID string) (env []string, release func()) {
	return s.issue(opID, true)
}

func (s *Server) issue(opID string, quiet bool) (env []string, release func()) {
	token := randomHex(32)
	s.mu.Lock()
	s.tokens[token] = opID
	if quiet {
		s.quiet[token] = true
	}
	s.mu.Unlock()
	env = []string{
		"SSH_ASKPASS=" + s.cfg.Executable,
		"SSH_ASKPASS_REQUIRE=force",
		EnvSock + "=" + s.sock,
		EnvToken + "=" + token,
	}
	if quiet {
		// https: git consults GIT_ASKPASS before core.askPass and SSH_ASKPASS;
		// point it at the refusing helper so a user's own GUI askpass is not run.
		env = append(env, "GIT_ASKPASS="+s.cfg.Executable)
	}
	if runtime.GOOS != "windows" && os.Getenv("DISPLAY") == "" {
		env = append(env, "DISPLAY=:0")
	}
	return env, func() { s.revoke(token) }
}

// revoke invalidates token and fails every prompt that came in with it, so
// no answer can reach a helper whose command has finished.
func (s *Server) revoke(token string) {
	s.mu.Lock()
	delete(s.tokens, token)
	delete(s.quiet, token)
	removed, next := s.removeWhere(func(p *pending) bool { return p.token == token })
	s.mu.Unlock()
	s.failRemoved(removed, next)
}

// tokenLive reports whether token is still issued. Caller holds s.mu.
func (s *Server) tokenLive(token string) bool {
	_, ok := s.tokens[token]
	return ok
}

// lookupToken returns the opID for token, comparing in constant time.
func (s *Server) lookupToken(token string) (opID string, quiet, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for t, op := range s.tokens {
		if subtle.ConstantTimeCompare([]byte(t), []byte(token)) == 1 {
			opID, quiet, ok = op, s.quiet[t], true
		}
	}
	return opID, quiet, ok
}

func (s *Server) acceptLoop() {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return
		}
		go s.handle(conn)
	}
}

func (s *Server) handle(conn net.Conn) {
	defer conn.Close()
	conn.SetReadDeadline(time.Now().Add(requestTimeout))
	br := bufio.NewReaderSize(conn, maxMessage)
	line, err := br.ReadSlice('\n')
	if err != nil {
		return
	}
	conn.SetReadDeadline(time.Time{})
	var req request
	if json.Unmarshal(line, &req) != nil {
		writeResponse(conn, response{})
		return
	}
	token := req.Token
	opID, quiet, ok := s.lookupToken(token)
	if !ok {
		writeResponse(conn, response{})
		return
	}

	kind, keyPath := Classify(req.Prompt)
	verifiable := false
	if kind == KindPassphrase {
		keyPath = NormalizeKeyPath(keyPath)
		if pass, err := s.cfg.Cache.Get(keyPath); err == nil {
			if VerifyHook(keyPath, pass) == VerifyOK {
				// Verify is slow; the command may have ended meanwhile.
				s.mu.Lock()
				live := s.tokenLive(token)
				s.mu.Unlock()
				if live {
					writeResponse(conn, response{OK: true, Answer: pass})
				} else {
					writeResponse(conn, response{})
				}
				return
			}
			s.cfg.Cache.Delete(keyPath)
		}
		verifiable = Verifiable(keyPath)
	}
	if quiet { // no remembered answer: refuse, show nothing
		writeResponse(conn, response{})
		return
	}
	p := &pending{
		prompt: Prompt{
			ID: randomHex(16), Kind: kind, Text: req.Prompt, KeyPath: keyPath,
			CanRemember: verifiable, Verifiable: verifiable,
		},
		opID:  opID,
		token: token,
		reply: make(chan response, 1),
	}
	if !s.enqueue(p) {
		writeResponse(conn, response{})
		return
	}

	// The helper sends nothing more; a read returning means it went away.
	go func() {
		var buf [1]byte
		for {
			if _, err := br.Read(buf[:]); err != nil {
				s.drop(p.prompt.ID)
				return
			}
		}
	}()
	writeResponse(conn, <-p.reply)
}

func writeResponse(conn net.Conn, r response) {
	b, _ := json.Marshal(r)
	conn.Write(append(b, '\n'))
}

// enqueue adds p to the queue, showing it if nothing else is shown.
func (s *Server) enqueue(p *pending) bool {
	s.mu.Lock()
	if s.closed || !s.tokenLive(p.token) {
		s.mu.Unlock()
		return false
	}
	s.pending[p.prompt.ID] = p
	s.queue = append(s.queue, p)
	show := len(s.queue) == 1
	s.mu.Unlock()
	if show {
		s.cfg.UI.Show(p.prompt)
	}
	return true
}

// removeWhere takes every pending prompt matching match out of the queue.
// next is the prompt to show if the one being shown was removed.
// Caller holds s.mu.
func (s *Server) removeWhere(match func(*pending) bool) (removed []*pending, next *pending) {
	var head *pending
	if len(s.queue) > 0 {
		head = s.queue[0]
	}
	kept := s.queue[:0]
	for _, p := range s.queue {
		if match(p) {
			removed = append(removed, p)
			delete(s.pending, p.prompt.ID)
		} else {
			kept = append(kept, p)
		}
	}
	for i := len(kept); i < len(s.queue); i++ {
		s.queue[i] = nil
	}
	s.queue = kept
	if head != nil && match(head) && len(s.queue) > 0 {
		next = s.queue[0]
	}
	return removed, next
}

// remove takes prompt id out of the queue. Caller holds s.mu.
func (s *Server) remove(id string) (p *pending, next *pending) {
	removed, next := s.removeWhere(func(q *pending) bool { return q.prompt.ID == id })
	if len(removed) == 0 {
		return nil, nil
	}
	return removed[0], next
}

// failRemoved answers removed prompts with ok:false, closes them in the UI
// and shows next. Called without s.mu.
func (s *Server) failRemoved(removed []*pending, next *pending) {
	for _, p := range removed {
		p.reply <- response{}
		s.cfg.UI.Cancel(p.prompt.ID)
	}
	if next != nil {
		s.cfg.UI.Show(next.prompt)
	}
}

// drop handles a helper that disconnected before being answered.
func (s *Server) drop(id string) {
	s.mu.Lock()
	removed, next := s.removeWhere(func(q *pending) bool { return q.prompt.ID == id })
	s.mu.Unlock()
	s.failRemoved(removed, next)
}

// Answer delivers the user's reply to prompt id. For a verifiable passphrase
// prompt a wrong answer returns ErrWrongPassphrase and leaves the prompt
// open; a correct one is cached when remember is set.
func (s *Server) Answer(id, answer string, remember, cancelled bool) error {
	s.mu.Lock()
	p := s.pending[id]
	s.mu.Unlock()
	if p == nil {
		return errUnknownPrompt
	}

	if !cancelled && p.prompt.Verifiable {
		switch VerifyHook(p.prompt.KeyPath, answer) {
		case VerifyWrong:
			return ErrWrongPassphrase
		case VerifyOK:
			if remember {
				s.cfg.Cache.Set(p.prompt.KeyPath, answer)
			}
		}
	}

	// Removal and the token check happen under one lock with revoke, so an
	// OK reply is only ever decided while the token is live.
	s.mu.Lock()
	p, next := s.remove(id)
	live := p != nil && s.tokenLive(p.token)
	s.mu.Unlock()
	if p == nil {
		return errUnknownPrompt
	}
	if !live {
		s.failRemoved([]*pending{p}, next)
		return errUnknownPrompt
	}
	if cancelled {
		p.reply <- response{}
		if p.opID != "" && s.cfg.CancelOp != nil {
			s.cfg.CancelOp(p.opID)
		}
	} else {
		p.reply <- response{OK: true, Answer: answer}
	}
	if next != nil {
		s.cfg.UI.Show(next.prompt)
	}
	return nil
}

// Close stops accepting helpers, fails every pending prompt and removes the
// socket directory.
func (s *Server) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	var shown string
	if len(s.queue) > 0 {
		shown = s.queue[0].prompt.ID
	}
	for _, p := range s.queue {
		p.reply <- response{}
	}
	s.queue = nil
	s.pending = map[string]*pending{}
	s.tokens = map[string]string{}
	s.quiet = map[string]bool{}
	s.mu.Unlock()

	if shown != "" {
		s.cfg.UI.Cancel(shown)
	}
	err := s.ln.Close()
	if rerr := os.RemoveAll(s.dir); err == nil {
		err = rerr
	}
	return err
}
