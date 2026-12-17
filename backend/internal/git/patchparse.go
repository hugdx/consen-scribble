package git

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// MaxPatchFileSize is the largest patch file ParsePatchFile reads (16 MiB, like
// MaxBlobData). The result crosses the Wails bridge as JSON holding every
// file's Raw text plus one DiffLine object per line, several times the file size.
const MaxPatchFileSize = 16 << 20

// mboxFrom is the magic line format-patch puts in front of every message.
var mboxFrom = regexp.MustCompile(`^From [0-9a-f]{40,64} Mon Sep 17 00:00:00 2001$`)

// ParsePatchText parses a patch file: a format-patch mbox (one entry per
// message, cover letters have no files) or a plain diff (one entry without
// headers). Never returns nil.
func ParsePatchText(raw string) []PatchCommit {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	res := []PatchCommit{}
	var msgs []string
	var cur []string
	started := false
	for _, l := range strings.SplitAfter(raw, "\n") {
		if mboxFrom.MatchString(strings.TrimRight(l, "\n")) {
			if started {
				msgs = append(msgs, strings.Join(cur, ""))
			}
			cur, started = nil, true
		}
		cur = append(cur, l)
	}
	if started {
		return append(res, parseMboxMessages(append(msgs, strings.Join(cur, "")))...)
	}
	if strings.TrimSpace(raw) == "" {
		return res
	}
	return append(res, parseMessage(raw, false))
}

func parseMboxMessages(msgs []string) []PatchCommit {
	res := make([]PatchCommit, 0, len(msgs))
	for _, m := range msgs {
		res = append(res, parseMessage(m, true))
	}
	return res
}

// parseMessage parses one message. With mbox set the text starts with the
// "From <hash> Mon Sep 17 …" line.
func parseMessage(text string, mbox bool) PatchCommit {
	c := PatchCommit{Files: []FileDiff{}}
	body := text
	if mbox {
		first, rest, _ := strings.Cut(text, "\n")
		c.Hash = strings.Fields(first)[1]
		body = rest
		if m, err := mail.ReadMessage(strings.NewReader(rest)); err == nil {
			c.Author, c.Email = parseFrom(m.Header.Get("From"))
			c.Date = m.Header.Get("Date")
			c.Subject = cleanSubject(decodeHeader(m.Header.Get("Subject")))
			if data, err := io.ReadAll(decodeBody(m.Body, m.Header.Get("Content-Transfer-Encoding"))); err == nil {
				body = string(data)
				if isEncoded(m.Header.Get("Content-Transfer-Encoding")) {
					body = strings.ReplaceAll(body, "\r\n", "\n") // decoded text may carry CRLF (Ruling 6)
				}
			}
		} else if _, after, ok := strings.Cut(rest, "\n\n"); ok {
			body = after // unparsable headers: keep them out of the message
		}
	}
	msgPart, diffPart := splitMessageAndDiff(body, mbox)
	c.Message = strings.TrimSpace(msgPart)
	if diffPart != "" {
		c.Files = ParsePatch(diffPart)
	}
	return c
}

// splitMessageAndDiff returns the commit message (text before the "---"
// separator) and the diff text, without the mail signature and trailing blank
// lines.
func splitMessageAndDiff(body string, mbox bool) (string, string) {
	lines := strings.SplitAfter(body, "\n")
	diffAt := -1
	off := 0
	diffOff := len(body)
	for i, l := range lines {
		if strings.HasPrefix(l, "diff --git ") || strings.HasPrefix(l, "diff --cc ") {
			diffAt, diffOff = i, off
			break
		}
		off += len(l)
	}
	msgEnd := diffOff
	if mbox {
		off = 0
		for i, l := range lines {
			if diffAt >= 0 && i >= diffAt {
				break
			}
			if strings.TrimRight(l, " \t\n") == "---" {
				msgEnd = off
				break
			}
			off += len(l)
		}
	} else {
		msgEnd = 0
	}
	if diffAt < 0 {
		return cutSignature(body[:msgEnd]), "" // cover letter: drop the mail footer
	}
	diff := cutSignature(body[diffOff:])
	diff = strings.TrimRight(diff, "\n")
	if diff != "" {
		diff += "\n"
	}
	return body[:msgEnd], diff
}

// cutSignature removes a trailing mail signature ("-- " line followed by a few
// text lines). A "-- " line inside a hunk (a deleted "- " line) is followed by
// more hunk lines, which a signature never starts with.
func cutSignature(diff string) string {
	lines := strings.SplitAfter(strings.TrimRight(diff, "\n"), "\n")
	for i := len(lines) - 1; i >= 0 && len(lines)-i <= 11; i-- {
		if lines[i] != "-- \n" && lines[i] != "-- " {
			continue
		}
		if i == len(lines)-1 {
			return diff // nothing follows: a deleted "- " line, not a signature
		}
		if strings.ContainsAny(lines[i+1][:1], " +-@\\") || strings.HasPrefix(lines[i+1], "diff ") {
			return diff
		}
		return strings.Join(lines[:i], "")
	}
	return diff
}

// decodeBody undoes a quoted-printable or base64 Content-Transfer-Encoding. If
// the body does not decode, the raw text is used.
func isEncoded(encoding string) bool {
	e := strings.ToLower(strings.TrimSpace(encoding))
	return e == "quoted-printable" || e == "base64"
}

func decodeBody(r io.Reader, encoding string) io.Reader {
	raw, err := io.ReadAll(r)
	if err != nil {
		return strings.NewReader("")
	}
	var dec io.Reader
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "quoted-printable":
		dec = quotedprintable.NewReader(bytes.NewReader(raw))
	case "base64":
		dec = base64.NewDecoder(base64.StdEncoding, strings.NewReader(strings.ReplaceAll(string(raw), "\n", "")))
	default:
		return bytes.NewReader(raw)
	}
	if out, err := io.ReadAll(dec); err == nil {
		return bytes.NewReader(out)
	}
	return bytes.NewReader(raw)
}

var wordDecoder = new(mime.WordDecoder)

func decodeHeader(s string) string {
	if d, err := wordDecoder.DecodeHeader(s); err == nil {
		return d
	}
	return s
}

func parseFrom(h string) (name, email string) {
	if a, err := mail.ParseAddress(h); err == nil {
		return a.Name, a.Address
	}
	h = decodeHeader(h)
	if i := strings.LastIndex(h, "<"); i >= 0 && strings.HasSuffix(strings.TrimSpace(h), ">") {
		return strings.Trim(strings.TrimSpace(h[:i]), `"`), strings.TrimSuffix(strings.TrimSpace(h[i+1:]), ">")
	}
	return "", strings.TrimSpace(h)
}

// cleanSubject removes the leading "[PATCH …]" groups.
func cleanSubject(s string) string {
	s = strings.TrimSpace(s)
	for strings.HasPrefix(s, "[") {
		end := strings.Index(s, "]")
		if end < 0 {
			break
		}
		s = strings.TrimSpace(s[end+1:])
	}
	return s
}

// ParsePatchFile reads and parses a patch file (at most MaxPatchFileSize).
func ParsePatchFile(path string) ([]PatchCommit, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if fi.IsDir() {
		return nil, fmt.Errorf("%s is a folder", path)
	}
	if fi.Size() > MaxPatchFileSize {
		return nil, fmt.Errorf("patch file too large to view (over %d MiB)", MaxPatchFileSize>>20)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParsePatchText(string(data)), nil
}

// AmCurrentPatch parses the patch `git am` is stopped on.
func (r *Runner) AmCurrentPatch(ctx context.Context) ([]PatchCommit, error) {
	st, p, err := r.stateAndPaths(ctx)
	if err != nil {
		return nil, err
	}
	if st != RepoApplying {
		return nil, errors.New("no patch application in progress")
	}
	n := atoi(readTrim(filepath.Join(p[1], "next")))
	f := filepath.Join(p[1], fmt.Sprintf("%04d", n))
	if n == 0 || !pathExists(f) {
		return nil, errors.New("no patch is being applied")
	}
	return ParsePatchFile(f)
}
