// Package clireq turns command lines into the requests the window acts on. It
// holds the pure parts of the CLI entry (exit codes, the forwarded-request
// queue, repository resolution) so they can be tested without package main.
package clireq

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"consen-scribble/internal/cli"
	"consen-scribble/internal/git"
)

// Request is what the frontend receives for a command line. Root is set for
// every command except clone, init and the empty one; init sets Dir; clone
// sets URL and Dir; blame and filehistory also set File (repository-relative,
// '/' separators). Error is non-empty when the request cannot be run.
type Request struct {
	Command string `json:"command"`
	Root    string `json:"root"`
	File    string `json:"file"`
	URL     string `json:"url"`
	Dir     string `json:"dir"`
	Error   string `json:"error"`
}

// Resolve finds the repository for inv. It never changes the app's open
// repository: the frontend opens Root through its own tab queue.
func Resolve(ctx context.Context, inv cli.Invocation) Request {
	req := Request{Command: inv.Command}
	switch inv.Command {
	case "":
		return req
	case "clone":
		req.URL, req.Dir = inv.URL, inv.Dir
		return req
	case "init":
		req.Dir = inv.Dir
		return req
	case "blame", "filehistory":
		root, rel, err := (&git.Runner{}).RepoRelative(ctx, inv.File)
		if err != nil {
			req.Error = git.RedactURL(err.Error())
			return req
		}
		req.Root, req.File = root, rel
		return req
	}
	root, err := topLevel(ctx, inv.Dir)
	if err != nil {
		req.Error = git.RedactURL(err.Error())
		return req
	}
	req.Root = root
	return req
}

func topLevel(ctx context.Context, dir string) (string, error) {
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return "", fmt.Errorf("folder not found: %s", dir)
	}
	root, err := (&git.Runner{Dir: dir}).TopLevel(ctx)
	if err != nil {
		if strings.Contains(err.Error(), "not a git repository") {
			return "", fmt.Errorf("not a git repository: %s", dir)
		}
		return "", err
	}
	return filepath.Clean(root), nil // git prints '/' separators on Windows
}

// MaxPending is the most requests the queue keeps; the oldest are dropped.
const MaxPending = 8

// Queue holds requests until the frontend takes them: events emitted before
// the page subscribes are lost, so every request goes through here first.
type Queue struct {
	mu   sync.Mutex
	list []Request
}

func NewQueue() *Queue { return &Queue{} }

// Push appends r, dropping the oldest entries beyond MaxPending.
func (q *Queue) Push(r Request) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.list = append(q.list, r)
	if n := len(q.list) - MaxPending; n > 0 {
		q.list = append([]Request(nil), q.list[n:]...)
	}
}

// Take waits until started is closed (at most wait), then returns and clears
// the queue, oldest first. The result is never nil.
func (q *Queue) Take(started <-chan struct{}, wait time.Duration) []Request {
	if started != nil {
		t := time.NewTimer(wait)
		select {
		case <-started:
		case <-t.C:
		}
		t.Stop()
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	out := q.list
	q.list = nil
	if out == nil {
		out = []Request{}
	}
	return out
}

// Outcome is what the process does with its command line before Wails starts.
type Outcome struct {
	Exit           int
	Stdout, Stderr string
	Inv            cli.Invocation
	Run            bool // start the GUI (Inv may be empty); otherwise print and exit with Exit
}

// Start parses the process arguments (without the program name). Exit codes:
// 0 for help, version and a normal run; 2 for a usage error.
func Start(args []string, cwd string, isDir func(string) bool, version, commit string) Outcome {
	inv, err := cli.Parse(args, cwd, isDir)
	if err != nil {
		return Outcome{Exit: 2, Stderr: "consen-scribble: " + err.Error() + "\n\n" + cli.Usage}
	}
	switch {
	case inv.Help:
		return Outcome{Stdout: cli.Usage}
	case inv.Version:
		return Outcome{Stdout: VersionLine(version, commit)}
	}
	return Outcome{Inv: inv, Run: true}
}

// VersionLine is the --version output.
func VersionLine(version, commit string) string {
	if commit == "" {
		return "Consen - Scribble " + version + "\n"
	}
	return "Consen - Scribble " + version + " (" + commit + ")\n"
}

// UniqueID is the single-instance id. A dev build has its own, so `wails dev`
// never forwards to an installed copy.
func UniqueID(version string) string {
	if version == "dev" {
		return "com.consen.scribble.dev"
	}
	return "com.consen.scribble"
}

// ForwardOSArgs returns os.Args with the working directory embedded, so a
// forward to a running instance keeps relative paths right (macOS reports the
// executable's folder instead). With no arguments, or when the working
// directory is unknown (cwd == ""), osArgs is returned unchanged.
func ForwardOSArgs(osArgs []string, cwd string) []string {
	if len(osArgs) <= 1 || cwd == "" {
		return osArgs
	}
	return append([]string{osArgs[0]}, cli.ForwardArgs(osArgs[1:], cwd)...)
}

// FromSecondInstance resolves the arguments a second launch forwarded. ok is
// false when the launch only raises the window (no command, help, version). A
// parse error comes back as a request with Error set. wd is only the fallback
// working directory: a --cwd argument wins.
func FromSecondInstance(ctx context.Context, args []string, wd string, isDir func(string) bool) (Request, bool) {
	inv, err := cli.Parse(args, wd, isDir)
	if err != nil {
		return Request{Error: err.Error()}, true
	}
	if inv.Command == "" {
		return Request{}, false
	}
	return Resolve(ctx, inv), true
}
