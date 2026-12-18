//go:build windows

package terminal

import "errors"

// Start is replaced by the ConPTY implementation.
func Start(spec Spec) (Process, error) { return nil, errors.New("not implemented") }
