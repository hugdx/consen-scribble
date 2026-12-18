// Package editor implements the git editor the app installs for rebases: a
// self-exec helper (GIT_EDITOR / GIT_SEQUENCE_EDITOR) and the server through
// which the helper asks the running app for commit messages.
package editor

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// HelperFlag is the first argument that makes the executable act as git's editor.
const HelperFlag = "--consen-git-editor"

const (
	EnvSeqTodo    = "CONSEN_SEQ_TODO"    // sequence editor: path of the prepared todo to copy over git's
	EnvSeqCapture = "CONSEN_SEQ_CAPTURE" // sequence editor: copy git's todo here, then exit 1
	EnvMsgPreset  = "CONSEN_MSG_PRESET"  // dir of <full-hash> files holding ready messages
	EnvSock       = "CONSEN_EDITOR_SOCK"
	EnvToken      = "CONSEN_EDITOR_TOKEN"
)

// maxLine bounds one wire line (request or response).
const maxLine = 1 << 20

// dialTimeout bounds connecting to the app so git never hangs on a dead socket.
const dialTimeout = 5 * time.Second

// IsHelperInvocation reports whether args (os.Args[1:]) start the editor helper.
func IsHelperInvocation(args []string) bool {
	return len(args) >= 2 && args[0] == HelperFlag
}

// ShellQuote quotes s for a POSIX shell (git runs editors through sh on every
// platform, including Git for Windows).
func ShellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// EditorCommand returns the GIT_EDITOR / GIT_SEQUENCE_EDITOR value for exe.
func EditorCommand(exe string) string {
	return ShellQuote(exe) + " " + HelperFlag
}

type request struct {
	Token  string `json:"token"`
	Action string `json:"action"`
	Hash   string `json:"hash"`
	Text   string `json:"text"`
}

type response struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

// RunHelper runs the editor on the file given as the last element of args and
// returns the exit code git sees.
func RunHelper(args []string) int {
	if len(args) == 0 {
		return 1
	}
	file := args[len(args)-1]
	if filepath.Base(file) == "git-rebase-todo" {
		return runSequence(file)
	}
	return runMessage(file)
}

func runSequence(file string) int {
	if capture := os.Getenv(EnvSeqCapture); capture != "" {
		b, err := os.ReadFile(file)
		if err != nil || os.WriteFile(capture, b, 0o600) != nil {
			return 1
		}
		return 1
	}
	if todo := os.Getenv(EnvSeqTodo); todo != "" {
		b, err := os.ReadFile(todo)
		if err != nil || os.WriteFile(file, b, 0o600) != nil {
			return 1
		}
		return 0
	}
	return 1
}

func runMessage(file string) int {
	raw, err := os.ReadFile(file)
	if err != nil {
		return 1
	}
	text := string(raw)
	action, hash, arg := LastDone(filepath.Dir(file))
	ask := action == "reword" || action == "squash" || (action == "fixup" && arg == "-c") ||
		strings.Contains(text, "# This is a combination of")

	if ask {
		if m, ok := presetMessage(hash); ok {
			return write(file, m)
		}
		if os.Getenv(EnvSock) != "" {
			m, ok := askApp(action, hash, text)
			if !ok {
				return 1
			}
			return write(file, strings.ReplaceAll(m, "\r\n", "\n")+"\n")
		}
		// A reword needs the user's text: stop the rebase visibly. Squash and
		// fixup -c fall back to git's own default message (as with GIT_EDITOR=true),
		// so Continue keeps working when the prompt server is unavailable.
		if action == "reword" {
			return 1
		}
	}
	msg, _ := SplitComments(text)
	return write(file, msg+"\n")
}

func write(file, content string) int {
	if os.WriteFile(file, []byte(content), 0o644) != nil {
		return 1
	}
	return 0
}

// presetMessage reads <EnvMsgPreset>/<hash>; hash must be a plain file name.
func presetMessage(hash string) (string, bool) {
	dir := os.Getenv(EnvMsgPreset)
	if dir == "" || hash == "" || filepath.Base(hash) != hash || hash == "." || hash == ".." {
		return "", false
	}
	b, err := os.ReadFile(filepath.Join(dir, hash))
	if err != nil {
		return "", false
	}
	return string(b), true
}

// askApp sends the message to the app and waits, without a deadline, for the
// user's answer. Any transport failure (including the app going away) is not ok.
func askApp(action, hash, text string) (string, bool) {
	conn, err := net.DialTimeout("unix", os.Getenv(EnvSock), dialTimeout)
	if err != nil {
		return "", false
	}
	defer conn.Close()
	req, err := json.Marshal(request{Token: os.Getenv(EnvToken), Action: action, Hash: hash, Text: text})
	if err != nil || len(req)+1 > maxLine {
		return "", false
	}
	conn.SetWriteDeadline(time.Now().Add(dialTimeout))
	if _, err := conn.Write(append(req, '\n')); err != nil {
		return "", false
	}
	line, err := bufio.NewReaderSize(conn, maxLine).ReadSlice('\n')
	if err != nil { // includes bufio.ErrBufferFull: response over the limit
		return "", false
	}
	var resp response
	if json.Unmarshal(line, &resp) != nil || !resp.OK {
		return "", false
	}
	return resp.Message, true
}
