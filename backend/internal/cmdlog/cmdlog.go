// Package cmdlog keeps a ring of the last Capacity commands (git and scripts)
// with exit code, duration and the tail of their error output. It imports only
// the standard library and stores what it is given: callers redact first.
package cmdlog

import (
	"fmt"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	// Capacity is the number of entries kept.
	Capacity = 1000
	maxArgs  = 64
	maxArg   = 1024
	maxOut   = 4096
)

// Entry is one logged command.
type Entry struct {
	ID        int64    `json:"id"`
	Seq       int64    `json:"seq"`  // log sequence of the entry's last change
	Kind      string   `json:"kind"` // "git" | "script"
	Dir       string   `json:"dir"`
	Args      []string `json:"args"`
	OpID      string   `json:"opId"`
	Started   int64    `json:"started"`  // unix ms
	Duration  int64    `json:"duration"` // ms, -1 while running
	ExitCode  int      `json:"exitCode"` // -1 killed / not started / running
	Cancelled bool     `json:"cancelled"`
	Output    string   `json:"output"`
}

// Page is the answer to Since.
type Page struct {
	Entries []Entry `json:"entries"`
	Seq     int64   `json:"seq"`
}

var (
	mu     sync.Mutex
	ring   []Entry // oldest first, at most Capacity
	seq    int64
	nextID int64
)

// capArgs copies args, bounding their count and length.
func capArgs(args []string) []string {
	n := len(args)
	if n > maxArgs {
		n = maxArgs - 1
	}
	out := make([]string, 0, maxArgs)
	for _, a := range args[:n] {
		out = append(out, capString(a, maxArg))
	}
	if len(args) > maxArgs {
		out = append(out, fmt.Sprintf("… (%d more)", len(args)-n))
	}
	return out
}

// capString cuts s to max bytes at a UTF-8 boundary and appends "…" if cut.
func capString(s string, max int) string {
	if len(s) <= max {
		return s
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
}

// tail keeps the last max bytes of s, starting at a UTF-8 boundary.
func tail(s string, max int) string {
	if len(s) <= max {
		return s
	}
	i := len(s) - max
	for i < len(s) && !utf8.RuneStart(s[i]) {
		i++
	}
	return s[i:]
}

// Start records a running command and returns its ID.
func Start(kind, dir string, args []string, opID string) int64 {
	a := capArgs(args)
	mu.Lock()
	defer mu.Unlock()
	nextID++
	seq++
	if len(ring) >= Capacity {
		// Copy down rather than reslice so the backing array never grows.
		copy(ring, ring[len(ring)-Capacity+1:])
		ring = ring[:Capacity-1]
	}
	ring = append(ring, Entry{
		ID: nextID, Seq: seq, Kind: kind, Dir: dir, Args: a, OpID: opID,
		Started: time.Now().UnixMilli(), Duration: -1, ExitCode: -1,
	})
	return nextID
}

// Finish completes the entry. An unknown or evicted id is ignored.
func Finish(id int64, exitCode int, cancelled bool, output string) {
	out := tail(output, maxOut)
	mu.Lock()
	defer mu.Unlock()
	// IDs ascend, so the entry is found by binary search.
	lo, hi := 0, len(ring)
	for lo < hi {
		m := (lo + hi) / 2
		if ring[m].ID < id {
			lo = m + 1
		} else {
			hi = m
		}
	}
	if lo == len(ring) || ring[lo].ID != id {
		return
	}
	seq++
	e := &ring[lo]
	e.Seq = seq
	e.Duration = max(time.Now().UnixMilli()-e.Started, 0)
	e.ExitCode, e.Cancelled, e.Output = exitCode, cancelled, out
}

// Since returns the entries changed after seq, oldest first, and the current
// seq. Entries is never nil.
func Since(s int64) Page {
	mu.Lock()
	defer mu.Unlock()
	out := []Entry{}
	for _, e := range ring {
		if e.Seq > s {
			e.Args = append([]string{}, e.Args...)
			out = append(out, e)
		}
	}
	return Page{Entries: out, Seq: seq}
}

// Clear empties the ring and returns the new seq.
func Clear() int64 {
	mu.Lock()
	defer mu.Unlock()
	ring = ring[:0]
	seq++
	return seq
}
