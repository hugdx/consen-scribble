// Package avatar builds avatar source URLs, caches the images on disk and
// serves them to the web view from a local path. Only Go fetches from the
// internet, and only when the user chose an avatar provider that needs it.
package avatar

import (
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"strconv"
	"strings"

	"consen-scribble/internal/settings"
)

// Path is the local path the asset middleware answers.
const Path = "/_consen/avatar"

// NormalizeEmail is the form every provider hash is computed from.
func NormalizeEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

// Bucket maps a requested pixel size to one of 32, 64 or 128.
func Bucket(size int) int {
	switch {
	case size <= 32:
		return 32
	case size <= 64:
		return 64
	}
	return 128
}

// SourceURL is where the avatar of email comes from. It is false for the
// off and initials providers and for an empty e-mail: those never fetch.
func SourceURL(p settings.Avatars, email string, size int) (string, bool) {
	e := NormalizeEmail(email)
	if e == "" {
		return "", false
	}
	px := strconv.Itoa(Bucket(size))
	s256 := sha256.Sum256([]byte(e))
	switch p.Provider {
	case "gravatar":
		return "https://gravatar.com/avatar/" + hex.EncodeToString(s256[:]) + "?s=" + px + "&d=404", true
	case "custom":
		t := p.CustomURL
		if !strings.HasPrefix(t, "https://") && !strings.HasPrefix(t, "http://") {
			return "", false
		}
		m5 := md5.Sum([]byte(e))
		return strings.NewReplacer(
			"{email}", url.QueryEscape(e),
			"{md5}", hex.EncodeToString(m5[:]),
			"{sha256}", hex.EncodeToString(s256[:]),
			"{size}", px,
		).Replace(t), true
	}
	return "", false
}
