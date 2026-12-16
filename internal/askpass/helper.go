package askpass

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
)

const (
	// EnvSock names the env var holding the server's socket path.
	EnvSock = "CONSEN_ASKPASS_SOCK"
	// EnvToken names the env var holding the per-command token.
	EnvToken = "CONSEN_ASKPASS_TOKEN"
)

// maxMessage bounds one wire message (request or response line).
const maxMessage = 64 << 10

type request struct {
	Token  string `json:"token"`
	Prompt string `json:"prompt"`
}

type response struct {
	OK     bool   `json:"ok"`
	Answer string `json:"answer"`
}

// HelperRequested reports whether the process was started by ssh as the
// askpass helper.
func HelperRequested() bool { return os.Getenv(EnvSock) != "" }

// RunHelper forwards the prompt in args[0] to the running app and writes the
// answer to stdout. It returns the process exit code: 0 when answered, 1
// otherwise.
func RunHelper(args []string, stdout io.Writer) int {
	prompt := ""
	if len(args) > 0 {
		prompt = args[0]
	}
	conn, err := net.Dial("unix", os.Getenv(EnvSock))
	if err != nil {
		return 1
	}
	defer conn.Close()

	req, err := json.Marshal(request{Token: os.Getenv(EnvToken), Prompt: prompt})
	if err != nil {
		return 1
	}
	if _, err := conn.Write(append(req, '\n')); err != nil {
		return 1
	}
	line, err := bufio.NewReaderSize(conn, maxMessage).ReadSlice('\n')
	if err != nil {
		return 1
	}
	var resp response
	if json.Unmarshal(line, &resp) != nil || !resp.OK {
		return 1
	}
	if _, err := fmt.Fprintln(stdout, resp.Answer); err != nil {
		return 1
	}
	return 0
}
