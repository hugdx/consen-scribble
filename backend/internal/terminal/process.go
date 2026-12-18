// Package terminal runs interactive shells on a pseudo-terminal and moves
// their output to the UI with batching and acknowledgement-based flow control.
package terminal

import "io"

// Size is a terminal size in character cells.
type Size struct{ Cols, Rows int }

// ClampSize makes a size usable: 0x0 means 80x24, columns stay in 2..1000
// and rows in 1..500.
func ClampSize(s Size) Size {
	if s.Cols == 0 && s.Rows == 0 {
		return Size{80, 24}
	}
	s.Cols = min(max(s.Cols, 2), 1000)
	s.Rows = min(max(s.Rows, 1), 500)
	return s
}

// Spec describes a shell to start. Shell and Args are executed as an argument
// vector, never through a shell string.
type Spec struct {
	Shell string
	Args  []string
	Dir   string
	Env   []string
	Size  Size
}

// Process is a running shell attached to a pseudo-terminal. Reading returns
// the terminal output, writing sends input.
type Process interface {
	io.Reader
	io.Writer
	Resize(Size) error
	// Kill ends the whole process tree. It is safe to call twice.
	Kill() error
	// Wait blocks until the shell exits and returns its exit code, or -1 when
	// it was killed by a signal or the code is unknown.
	Wait() (int, error)
}
