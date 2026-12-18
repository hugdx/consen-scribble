package netclient

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode"

	"consen-scribble/internal/git"
)

// minSecret is the shortest value Redact treats as a secret: a shorter one
// (an empty token above all) would mangle ordinary text.
const minSecret = 4

// HTTPError is a non-2xx answer. Message is already redacted.
type HTTPError struct {
	Status        int
	Host, Message string
}

func (e *HTTPError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("%s answered %d %s", e.Host, e.Status, http.StatusText(e.Status))
	}
	return fmt.Sprintf("%s answered %d: %s", e.Host, e.Status, e.Message)
}

// RateLimitError is returned without any network traffic while an origin is
// known to be rate limited.
type RateLimitError struct {
	Host  string
	Until time.Time
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("%s rate limit reached; try again after %s", e.Host, e.Until.Local().Format("15:04"))
}

// redacted carries a message with secrets removed and the original error for
// errors.Is / errors.As. The original of a transport error holds only the
// request URL, which never carries a token.
type redacted struct {
	msg string
	err error
}

func (r *redacted) Error() string { return r.msg }
func (r *redacted) Unwrap() error { return r.err }

// guardError is a request stopped by one of the origin rules.
type guardError struct{ msg string }

func (g *guardError) Error() string { return g.msg }

// Redact replaces each secret and its base64 form with "***", then hides
// credentials embedded in URLs. Secrets shorter than 4 bytes are skipped.
func Redact(s string, secrets ...string) string {
	var forms []string
	for _, sec := range secrets {
		if len(sec) < minSecret {
			continue
		}
		forms = append(forms, sec, base64.StdEncoding.EncodeToString([]byte(sec)))
	}
	// Longest first, so "user:secret" goes before "secret".
	sort.SliceStable(forms, func(i, j int) bool { return len(forms[i]) > len(forms[j]) })
	for _, f := range forms {
		s = strings.ReplaceAll(s, f, "***")
	}
	return git.RedactURL(s)
}

// plainText makes a server-supplied message safe to show on one line: valid
// UTF-8, control characters turned into spaces, at most max bytes.
func plainText(s string, max int) string {
	s = strings.ToValidUTF8(s, "")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if len(s) > max {
		cut := max
		for cut > 0 && !isRuneStart(s[cut]) {
			cut--
		}
		s = s[:cut]
	}
	return s
}

func isRuneStart(b byte) bool { return b&0xC0 != 0x80 }
