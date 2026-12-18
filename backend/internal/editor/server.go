package editor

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
	"sync"
	"time"
)

// MessagePrompt is one commit message the user is asked to edit.
type MessagePrompt struct {
	ID       string `json:"id"`
	Action   string `json:"action"` // reword | squash | fixup | "" (outside a rebase)
	Hash     string `json:"hash"`
	Message  string `json:"message"`  // SplitComments message
	Comments string `json:"comments"` // SplitComments comments
}

// UI displays message prompts; Cancel closes one whose helper went away.
type UI interface {
	Show(p MessagePrompt)
	Cancel(id string)
}

// ErrUnknownPrompt is returned by Answer for a prompt that is not open.
var ErrUnknownPrompt = errors.New("editor: unknown prompt")

// ErrMessageTooLarge is returned by Answer for a message the helper could not
// read back (the wire line is limited); the prompt stays open.
var ErrMessageTooLarge = errors.New(TooLargeCode + " message too large (limit 1 MiB)")

// TooLargeCode starts ErrMessageTooLarge's text; the frontend matches it
// (TOO_LARGE_CODE in features/rebase/messagePrompt.ts).
const TooLargeCode = "E_TOO_LARGE:"

// requestTimeout bounds how long a helper may take to send its request.
const requestTimeout = 10 * time.Second

type pending struct {
	prompt MessagePrompt
	token  string
	reply  chan response // buffered(1); receives exactly one value
}

// Server answers editor helpers over a private Unix socket.
type Server struct {
	ui   UI
	dir  string
	sock string
	ln   net.Listener

	mu      sync.Mutex
	closed  bool
	tokens  map[string]string // token -> opID
	pending map[string]*pending
}

// NewServer creates the socket in a fresh private temp dir and starts
// accepting helper connections.
func NewServer(ui UI) (*Server, error) {
	dir, err := os.MkdirTemp("", "consen-editor-")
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
		ui: ui, dir: dir, sock: sock, ln: ln,
		tokens:  map[string]string{},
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
// add to it. release revokes the token and cancels its prompts; it is safe to
// call more than once.
func (s *Server) Issue(opID string) (env []string, release func()) {
	token := randomHex(32)
	s.mu.Lock()
	s.tokens[token] = opID
	s.mu.Unlock()
	env = []string{EnvSock + "=" + s.sock, EnvToken + "=" + token}
	return env, func() { s.revoke(token) }
}

func (s *Server) revoke(token string) {
	var removed []*pending
	s.mu.Lock()
	delete(s.tokens, token)
	for id, p := range s.pending {
		if p.token == token {
			removed = append(removed, p)
			delete(s.pending, id)
		}
	}
	s.mu.Unlock()
	for _, p := range removed {
		p.reply <- response{}
		s.ui.Cancel(p.prompt.ID)
	}
}

func (s *Server) tokenLive(token string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	ok := false
	for t := range s.tokens {
		if subtle.ConstantTimeCompare([]byte(t), []byte(token)) == 1 {
			ok = true
		}
	}
	return ok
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
	br := bufio.NewReaderSize(conn, maxLine)
	line, err := br.ReadSlice('\n')
	if err != nil {
		return
	}
	conn.SetReadDeadline(time.Time{})
	var req request
	if json.Unmarshal(line, &req) != nil || !s.tokenLive(req.Token) {
		writeResponse(conn, response{})
		return
	}
	message, comments := SplitComments(req.Text)
	p := &pending{
		prompt: MessagePrompt{
			ID: randomHex(16), Action: req.Action, Hash: req.Hash,
			Message: message, Comments: comments,
		},
		token: req.Token,
		reply: make(chan response, 1),
	}
	s.mu.Lock()
	// Registration and the token check share one lock with revoke.
	_, live := s.tokens[req.Token]
	if s.closed || !live {
		s.mu.Unlock()
		writeResponse(conn, response{})
		return
	}
	s.pending[p.prompt.ID] = p
	s.mu.Unlock()
	s.ui.Show(p.prompt)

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

// drop handles a helper that disconnected before being answered.
func (s *Server) drop(id string) {
	s.mu.Lock()
	p := s.pending[id]
	delete(s.pending, id)
	s.mu.Unlock()
	if p != nil {
		p.reply <- response{}
		s.ui.Cancel(id)
	}
}

// Answer delivers the user's message to prompt id, or cancels it.
func (s *Server) Answer(id, message string, cancelled bool) error {
	if !cancelled {
		if b, err := json.Marshal(response{OK: true, Message: message}); err != nil || len(b)+1 > maxLine {
			return ErrMessageTooLarge
		}
	}
	s.mu.Lock()
	p := s.pending[id]
	delete(s.pending, id)
	s.mu.Unlock()
	if p == nil {
		return ErrUnknownPrompt
	}
	if cancelled {
		p.reply <- response{}
	} else {
		p.reply <- response{OK: true, Message: message}
	}
	return nil
}

// CancelAll fails every pending prompt (the helpers exit non-zero) and keeps
// the server running; used when the repository changes.
func (s *Server) CancelAll() {
	s.mu.Lock()
	pend := s.pending
	s.pending = map[string]*pending{}
	s.mu.Unlock()
	for _, p := range pend {
		p.reply <- response{}
		s.ui.Cancel(p.prompt.ID)
	}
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
	pend := s.pending
	s.pending = map[string]*pending{}
	s.tokens = map[string]string{}
	s.mu.Unlock()
	for _, p := range pend {
		p.reply <- response{}
		s.ui.Cancel(p.prompt.ID)
	}
	err := s.ln.Close()
	if rerr := os.RemoveAll(s.dir); err == nil {
		err = rerr
	}
	return err
}
