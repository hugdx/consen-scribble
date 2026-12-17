package hosting

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

const maxBrowserURL = 8192

// CheckBrowserURL accepts only an absolute http(s) address with a host, no
// whitespace or control characters and at most 8192 bytes. Every URL that comes
// from a server or the UI passes it before it is shown as a link or opened.
func CheckBrowserURL(raw string) error {
	if len(raw) > maxBrowserURL {
		return errors.New("the address is too long")
	}
	for _, c := range raw {
		if c < 0x20 || c == 0x7f || unicode.IsSpace(c) {
			return errors.New("the address contains a space or control character")
		}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return errors.New("the address is not valid")
	}
	if s := strings.ToLower(u.Scheme); s != "http" && s != "https" {
		return errors.New("only http and https addresses can be opened")
	}
	if u.Hostname() == "" {
		return errors.New("the address has no host")
	}
	return nil
}

// openerUnsafe are the bytes Wails' BrowserOpenURL refuses (urlValidator.go, v2.17.3).
const openerUnsafe = "$;|`\\<>*{}[]()~!^\""

// OpenerSafe percent-encodes every openerUnsafe byte and every byte >= 0x80
// (non-ASCII text: url.String() would otherwise re-escape it and expose a
// "~" or "$" the opener refuses) after the authority
// (path, query, fragment). The scheme and host are untouched. raw must
// already pass CheckBrowserURL.
func OpenerSafe(raw string) string {
	start := strings.Index(raw, "://") + 3
	if start < 3 {
		start = 0
	}
	end := start + strings.IndexAny(raw[start:], "/?#")
	if end < start { // no path: nothing after the authority
		return raw
	}
	var b strings.Builder
	b.WriteString(raw[:end])
	for i := end; i < len(raw); i++ {
		if c := raw[i]; c >= 0x80 || strings.IndexByte(openerUnsafe, c) >= 0 {
			const hex = "0123456789ABCDEF"
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&15])
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// ErrOpenerRefuses is returned when the URL still contains a byte the
// system-browser opener refuses (an IPv6 literal host, for example).
var ErrOpenerRefuses = errors.New("the system browser cannot be asked to open this address")

// openerRefuses is a Go copy of the regexp in Wails' urlValidator.go.
var openerRefuses = regexp.MustCompile("[;\\|`$\\\\<>*{}\\[\\]()~! \t\n\r]")

// CheckOpenable is CheckBrowserURL plus Wails' own check, so a URL that would
// be dropped silently is reported instead.
func CheckOpenable(raw string) error {
	if err := CheckBrowserURL(raw); err != nil {
		return err
	}
	u, err := url.Parse(raw)
	if err != nil || openerRefuses.MatchString(u.String()) {
		return ErrOpenerRefuses
	}
	return nil
}
