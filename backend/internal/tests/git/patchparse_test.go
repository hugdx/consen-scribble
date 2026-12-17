package gittests

import (
	. "consen-scribble/internal/git"

	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	hashA = "1111111111111111111111111111111111111111"
	hashB = "2222222222222222222222222222222222222222"
)

// twoPatches has the shape of git 2.53 format-patch output (two messages).
const twoPatches = "From " + hashA + " Mon Sep 17 00:00:00 2001\n" +
	"From: =?UTF-8?q?T=C3=ABst?= <t@e.com>\n" +
	"Date: Thu, 17 Dec 2026 15:06:15 +0700\n" +
	"Subject: [PATCH 1/2] =?UTF-8?q?c2=20=E1=BB=91?=\n =?UTF-8?q?_more?=\n" +
	"MIME-Version: 1.0\n" +
	"Content-Type: text/plain; charset=UTF-8\n" +
	"Content-Transfer-Encoding: 8bit\n" +
	"\n" +
	"Body line.\n\nSecond paragraph.\n" +
	"---\n" +
	" f.txt | 1 +\n" +
	" 1 file changed, 1 insertion(+)\n" +
	"\n" +
	"diff --git a/f.txt b/f.txt\n" +
	"index 1f25f40..3582182 100644\n" +
	"--- a/f.txt\n" +
	"+++ b/f.txt\n" +
	"@@ -1 +1,2 @@\n" +
	" l1\n" +
	"+l2\n" +
	"-- \n" +
	"2.53.0\n" +
	"\n" +
	"From " + hashB + " Mon Sep 17 00:00:00 2001\n" +
	"From: Plain <p@e.com>\n" +
	"Date: Fri, 18 Dec 2026 10:00:00 +0700\n" +
	"Subject: [PATCH 2/2] c3\n" +
	"\n" +
	"---\n" +
	" f.txt | 1 +\n" +
	" 1 file changed, 1 insertion(+)\n" +
	"\n" +
	"diff --git a/f.txt b/f.txt\n" +
	"index 3582182..4f2c2a1 100644\n" +
	"--- a/f.txt\n" +
	"+++ b/f.txt\n" +
	"@@ -1,2 +1,3 @@\n" +
	" l1\n" +
	" l2\n" +
	"+l3\n" +
	"-- \n" +
	"2.53.0\n" +
	"\n"

type lineKT struct {
	Kind DiffLineKind
	Text string
}

func hunkLines(f FileDiff) []lineKT {
	var res []lineKT
	for _, h := range f.Hunks {
		for _, l := range h.Lines {
			res = append(res, lineKT{l.Kind, l.Text})
		}
	}
	return res
}

func checkTwoPatches(t *testing.T, cs []PatchCommit) {
	t.Helper()
	if len(cs) != 2 {
		t.Fatalf("len = %d, want 2", len(cs))
	}
	c := cs[0]
	if c.Hash != hashA || c.Author != "Tëst" || c.Email != "t@e.com" || c.Subject != "c2 ố more" ||
		c.Message != "Body line.\n\nSecond paragraph." || c.Date != "Thu, 17 Dec 2026 15:06:15 +0700" {
		t.Fatalf("commit 0 = %+v", c)
	}
	if len(c.Files) != 1 || c.Files[0].Path != "f.txt" || len(c.Files[0].Hunks) != 1 {
		t.Fatalf("files = %+v", c.Files)
	}
	got := hunkLines(c.Files[0])
	if len(got) != 2 || got[0] != (lineKT{LineContext, "l1"}) || got[1] != (lineKT{LineAdd, "l2"}) {
		t.Fatalf("hunk lines = %+v", got)
	}
	for _, l := range got {
		if l.Kind == LineDelete {
			t.Fatalf("signature became a deleted line: %+v", got)
		}
	}
	if cs[1].Subject != "c3" || cs[1].Hash != hashB || cs[1].Author != "Plain" || len(cs[1].Files) != 1 {
		t.Fatalf("commit 1 = %+v", cs[1])
	}
	g1 := hunkLines(cs[1].Files[0])
	if len(g1) != 3 || g1[2] != (lineKT{LineAdd, "l3"}) {
		t.Fatalf("commit 1 lines = %+v", g1)
	}
}

func TestParsePatchTextFormatPatch(t *testing.T) {
	checkTwoPatches(t, ParsePatchText(twoPatches))
}

func TestParsePatchTextNoSignature(t *testing.T) {
	raw := strings.ReplaceAll(twoPatches, "-- \n2.53.0\n", "")
	checkTwoPatches(t, ParsePatchText(raw))
}

func TestParsePatchTextCoverLetterAndPrefixes(t *testing.T) {
	msg := func(subject string) string {
		return "From " + hashA + " Mon Sep 17 00:00:00 2001\nFrom: A <a@e.com>\nDate: Thu, 17 Dec 2026 15:06:15 +0700\nSubject: " + subject + "\n\n*** BLURB HERE ***\n\n f.txt | 1 +\n 1 file changed, 1 insertion(+)\n\n-- \n2.53.0\n\n"
	}
	cs := ParsePatchText(msg("[PATCH 0/2] *** SUBJECT HERE ***"))
	if len(cs) != 1 || cs[0].Files == nil || len(cs[0].Files) != 0 || cs[0].Subject != "*** SUBJECT HERE ***" ||
		cs[0].Message != "*** BLURB HERE ***\n\n f.txt | 1 +\n 1 file changed, 1 insertion(+)" {
		t.Fatalf("cover letter = %+v", cs)
	}
	for in, want := range map[string]string{
		"[RFC PATCH v2 3/5] x": "x",
		"[PATCH] [tag] y":      "y",
		"no prefix":            "no prefix",
	} {
		cs := ParsePatchText(msg(in))
		if len(cs) != 1 || cs[0].Subject != want {
			t.Errorf("subject %q -> %+v, want %q", in, cs, want)
		}
	}
}

func TestParsePatchTextPlainDiff(t *testing.T) {
	r := newTestRepo(t)
	a := commitFile(t, r, "a.txt", "1\n", "c1")
	writeFile(t, r, "b.txt", "x\n")
	writeFile(t, r, "a.txt", "1\n2\n")
	mustGit(t, r, "add", "--", "a.txt", "b.txt")
	mustGit(t, r, "commit", "-m", "c2")
	diff := mustGit(t, r, "diff", a, "HEAD") + "\n"
	cs := ParsePatchText(diff)
	if len(cs) != 1 || cs[0].Hash != "" || cs[0].Subject != "" || len(cs[0].Files) != 2 {
		t.Fatalf("plain diff = %+v", cs)
	}
	if got := ParsePatchText(""); got == nil || len(got) != 0 {
		t.Fatalf("empty = %#v, want empty non-nil", got)
	}
}

func TestParsePatchTextCRLF(t *testing.T) {
	cs := ParsePatchText(strings.ReplaceAll(twoPatches, "\n", "\r\n"))
	checkTwoPatches(t, cs)
	for _, c := range cs {
		for _, s := range []string{c.Subject, c.Message, c.Author, c.Date} {
			if strings.Contains(s, "\r") {
				t.Fatalf("CR in %q", s)
			}
		}
		for _, f := range c.Files {
			for _, h := range f.Hunks {
				for _, l := range h.Lines {
					if strings.Contains(l.Text, "\r") {
						t.Fatalf("CR in line %q", l.Text)
					}
				}
			}
		}
	}
}

func TestParsePatchFile(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "ố -x.txt", "1\n", "c1")
	h := commitFile(t, r, "ố -x.txt", "1\n2\n", "c2")
	ps := makePatches(t, r, "-1", h)
	cs, err := ParsePatchFile(ps[0])
	if err != nil || len(cs) != 1 || len(cs[0].Files) != 1 || cs[0].Files[0].Path != "ố -x.txt" || cs[0].Subject != "c2" {
		t.Fatalf("ParsePatchFile = %+v, %v", cs, err)
	}
	if _, err := ParsePatchFile(filepath.Join(t.TempDir(), "missing.patch")); err == nil {
		t.Fatal("missing file: want error")
	}
}

func TestParsePatchFileTooLarge(t *testing.T) {
	p := filepath.Join(t.TempDir(), "big.patch")
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(p, MaxPatchFileSize+1); err != nil {
		t.Fatal(err)
	}
	if _, err := ParsePatchFile(p); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("err = %v, want 'too large'", err)
	}
}

func TestAmCurrentPatch(t *testing.T) {
	b, _ := amStopped(t)
	cs, err := b.AmCurrentPatch(bctx)
	if err != nil || len(cs) != 1 || cs[0].Subject != "c2" || len(cs[0].Files) != 1 || cs[0].Files[0].Path != "f.txt" {
		t.Fatalf("AmCurrentPatch = %+v, %v", cs, err)
	}
	clean := newTestRepo(t)
	commitFile(t, clean, "f.txt", "1\n", "c1")
	if _, err := clean.AmCurrentPatch(bctx); err == nil || err.Error() != "no patch application in progress" {
		t.Fatalf("clean repo err = %v", err)
	}
}

func mboxMsg(headers, body string) string {
	return "From " + hashA + " Mon Sep 17 00:00:00 2001\nFrom: A <a@e.com>\nDate: Thu, 17 Dec 2026 15:06:15 +0700\nSubject: [PATCH] s\n" + headers + "\n" + body
}

func TestParsePatchTextQuotedPrintable(t *testing.T) {
	body := "Message a=3Db and a very long soft=\n wrapped line.\n---\n f.txt | 1 +\n\ndiff --git a/f.txt b/f.txt\n--- a/f.txt\n+++ b/f.txt\n@@ -1 +1,2 @@\n l1\n+a=3Db and =\nmore\n--=20\n2.53.0\n"
	cs := ParsePatchText(mboxMsg("Content-Transfer-Encoding: quoted-printable\n", body))
	if len(cs) != 1 || cs[0].Message != "Message a=b and a very long soft wrapped line." {
		t.Fatalf("message = %+v", cs)
	}
	got := hunkLines(cs[0].Files[0])
	if len(got) != 2 || got[1] != (lineKT{LineAdd, "a=b and more"}) {
		t.Fatalf("lines = %+v", got)
	}
}

func TestParsePatchTextBase64(t *testing.T) {
	plain := "Msg \u1ed1.\n---\n f.txt | 1 +\n\ndiff --git a/f.txt b/f.txt\n--- a/f.txt\n+++ b/f.txt\n@@ -1 +1,2 @@\n l1\n+l2\n-- \n2.53.0\n"
	enc := base64.StdEncoding.EncodeToString([]byte(plain))
	var wrapped strings.Builder
	for i := 0; i < len(enc); i += 76 {
		wrapped.WriteString(enc[i:min(i+76, len(enc))] + "\n")
	}
	cs := ParsePatchText(mboxMsg("Content-Transfer-Encoding: Base64\n", wrapped.String()))
	if len(cs) != 1 || cs[0].Message != "Msg \u1ed1." || len(cs[0].Files) != 1 || len(hunkLines(cs[0].Files[0])) != 2 {
		t.Fatalf("base64 = %+v", cs)
	}
	// An undecodable body falls back to the raw text.
	bad := ParsePatchText(mboxMsg("Content-Transfer-Encoding: base64\n", "!!! not base64 !!!\n---\n"))
	if len(bad) != 1 || bad[0].Message != "!!! not base64 !!!" {
		t.Fatalf("bad base64 = %+v", bad)
	}
}

func TestParsePatchTextBase64CRLF(t *testing.T) {
	plain := "Msg line.\r\n---\r\n f.txt | 1 +\r\n\r\ndiff --git a/f.txt b/f.txt\r\n--- a/f.txt\r\n+++ b/f.txt\r\n@@ -1 +1,2 @@\r\n l1\r\n+l2\r\n-- \r\n2.53.0\r\n"
	enc := base64.StdEncoding.EncodeToString([]byte(plain))
	var wrapped strings.Builder
	for i := 0; i < len(enc); i += 76 {
		wrapped.WriteString(enc[i:min(i+76, len(enc))] + "\n")
	}
	cs := ParsePatchText(mboxMsg("Content-Transfer-Encoding: base64\n", wrapped.String()))
	if len(cs) != 1 || len(cs[0].Files) != 1 {
		t.Fatalf("parsed = %+v", cs)
	}
	if strings.Contains(cs[0].Message, "\r") || cs[0].Message != "Msg line." {
		t.Fatalf("message = %q", cs[0].Message)
	}
	for _, l := range hunkLines(cs[0].Files[0]) {
		if strings.Contains(l.Text, "\r") {
			t.Fatalf("line keeps CR: %+v", l)
		}
	}
}

func TestParsePatchTextUnparsableHeaders(t *testing.T) {
	raw := "From " + hashA + " Mon Sep 17 00:00:00 2001\nthis is not a header\nSubject: x\n\nThe message.\n---\n"
	cs := ParsePatchText(raw)
	if len(cs) != 1 || cs[0].Message != "The message." {
		t.Fatalf("message = %+v", cs)
	}
}

func TestParsePatchTextLastLineDeletesDash(t *testing.T) {
	raw := mboxMsg("", "m\n---\n f.txt | 1 +\n\ndiff --git a/f.txt b/f.txt\n--- a/f.txt\n+++ b/f.txt\n@@ -1,2 +1 @@\n l1\n-- \n-- \n2.53.0\n")
	cs := ParsePatchText(raw)
	if len(cs) != 1 || len(cs[0].Files) != 1 {
		t.Fatalf("parsed = %+v", cs)
	}
	got := hunkLines(cs[0].Files[0])
	if len(got) != 2 || got[0] != (lineKT{LineContext, "l1"}) || got[1] != (lineKT{LineDelete, "- "}) {
		t.Fatalf("lines = %+v", got)
	}
}

func TestAmCurrentPatchMissingFile(t *testing.T) {
	b, _ := amStopped(t)
	dir := strings.TrimSpace(mustGit(t, b, "rev-parse", "--path-format=absolute", "--git-path", "rebase-apply"))
	if err := os.Remove(filepath.Join(dir, "0001")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.AmCurrentPatch(bctx); err == nil || err.Error() != "no patch is being applied" {
		t.Fatalf("err = %v", err)
	}
}
