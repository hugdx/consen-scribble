package terminal

import (
	"encoding/base64"
	"errors"
)

const (
	// MaxInput is the most bytes one input call may carry.
	MaxInput = 1 << 20
	// MaxAck is the most bytes one acknowledgement may report.
	MaxAck = 16 << 20
)

// DataEvent is the payload of "terminal:data"; Data is base64.
type DataEvent struct {
	ID   string `json:"id"`
	Data string `json:"data"`
}

// ExitEvent is the payload of "terminal:exit".
type ExitEvent struct {
	ID   string `json:"id"`
	Code int    `json:"code"`
}

type eventEmitter struct {
	emit func(name string, payload any)
	down func() bool
}

// NewEventEmitter makes an Emitter that sends Wails-style events. Nothing is
// sent once down reports true (the window may already be gone).
func NewEventEmitter(emit func(name string, payload any), down func() bool) Emitter {
	return eventEmitter{emit: emit, down: down}
}

func (e eventEmitter) Data(id string, b []byte) {
	if e.down() {
		return
	}
	e.emit("terminal:data", DataEvent{ID: id, Data: base64.StdEncoding.EncodeToString(b)})
}

func (e eventEmitter) Exit(id string, code int) {
	if e.down() {
		return
	}
	e.emit("terminal:exit", ExitEvent{ID: id, Code: code})
}

// DecodeInput decodes the base64 text of an input call.
func DecodeInput(s string) ([]byte, error) {
	if len(s) > base64.StdEncoding.EncodedLen(MaxInput) {
		return nil, errors.New("terminal input is too large")
	}
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, errors.New("invalid terminal input")
	}
	if len(b) > MaxInput {
		return nil, errors.New("terminal input is too large")
	}
	return b, nil
}

// SaneAck reports whether n is a believable acknowledgement size.
func SaneAck(n int) bool { return n > 0 && n <= MaxAck }
