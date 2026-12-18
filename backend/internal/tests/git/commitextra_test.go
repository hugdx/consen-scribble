package gittests

import (
	. "consen-scribble/internal/git"

	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

const fakeGPG = `#!/bin/sh
case "$*" in
*--verify*)
  cat >/dev/null
  echo '[GNUPG:] NEWSIG'
  echo '[GNUPG:] GOODSIG ABCDEF1234567890 Test Signer <s@e.com>'
  echo '[GNUPG:] VALIDSIG 0123456789ABCDEF0123456789ABCDEF01234567 2026-01-01 1 0 4 0 1 8 00 0123456789ABCDEF0123456789ABCDEF01234567'
  echo '[GNUPG:] TRUST_ULTIMATE 0 pgp'
  echo 'gpg: Good signature from "Test Signer <s@e.com>"' >&2
  ;;
*)
  cat >/dev/null
  printf '\n[GNUPG:] SIG_CREATED D 1 8 00 1234567890 ABCDEF\n' >&2
  printf -- '-----BEGIN PGP SIGNATURE-----\n\nZmFrZQ==\n-----END PGP SIGNATURE-----\n'
  ;;
esac
`

func TestSignatureUnsigned(t *testing.T) {
	r := newTestRepo(t)
	h := commitFile(t, r, "a.txt", "1\n", "one")
	s, err := r.Signature(bctx, h)
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != "N" || s.Signer != "" {
		t.Fatalf("got %+v", s)
	}
}

func TestSignatureGood(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake gpg is a shell script")
	}
	r := newTestRepo(t)
	script := filepath.Join(t.TempDir(), "fake-gpg")
	body := fakeGPG
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	mustGit(t, r, "config", "gpg.program", script)
	writeFile(t, r, "a.txt", "1\n")
	mustGit(t, r, "add", "-A")
	mustGit(t, r, "commit", "-q", "-S", "-m", "signed")
	s, err := r.Signature(bctx, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != "G" || s.Signer != "Test Signer <s@e.com>" || s.Key != "ABCDEF1234567890" ||
		s.Fingerprint != "0123456789ABCDEF0123456789ABCDEF01234567" || s.Trust != "ultimate" ||
		!strings.Contains(s.Output, "Good signature") {
		t.Fatalf("got %+v", s)
	}
}

// signedRepo returns a repo whose HEAD is signed by the fake gpg.
func signedRepo(t *testing.T) (*Runner, string) {
	t.Helper()
	r := newTestRepo(t)
	script := filepath.Join(t.TempDir(), "fake-gpg")
	if err := os.WriteFile(script, []byte(fakeGPG), 0o755); err != nil {
		t.Fatal(err)
	}
	mustGit(t, r, "config", "gpg.program", script)
	writeFile(t, r, "a.txt", "1\n")
	mustGit(t, r, "add", "-A")
	mustGit(t, r, "commit", "-q", "-S", "-m", "signed")
	return r, script
}

func TestSignatureShowSignatureConfig(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake gpg is a shell script")
	}
	r, _ := signedRepo(t)
	mustGit(t, r, "config", "log.showSignature", "true")
	s, err := r.Signature(bctx, "HEAD")
	if err != nil || s.Status != "G" {
		t.Fatalf("got %+v %v", s, err)
	}
	page, err := r.Log(bctx, LogOptions{Limit: 10, ShowNotes: true})
	if err != nil || len(page.Rows) != 1 || page.Rows[0].Commit.Subject != "signed" || len(page.Rows[0].Commit.Hash) != 40 {
		t.Fatalf("log: %+v %v", page, err)
	}
	d, err := r.CommitDetail(bctx, "HEAD")
	if err != nil || d.Commit.Subject != "signed" {
		t.Fatalf("detail: %+v %v", d.Commit, err)
	}
}

func TestSignatureNoGPG(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake gpg is a shell script")
	}
	r, _ := signedRepo(t)
	mustGit(t, r, "config", "gpg.program", "/nonexistent")
	s, err := r.Signature(bctx, "HEAD")
	if err != nil || s.Status != "E" || s.Output == "" {
		t.Fatalf("got %+v %v", s, err)
	}
}

func TestNotes(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "a.txt", "1\n", "one")
	n, err := r.Notes(bctx, "HEAD")
	if err != nil || n != "" {
		t.Fatalf("empty: %q %v", n, err)
	}
	if err := r.SetNote(bctx, "HEAD", "line1\n-x note\n"); err != nil {
		t.Fatal(err)
	}
	if n, _ := r.Notes(bctx, "HEAD"); n != "line1\n-x note" {
		t.Fatalf("got %q", n)
	}
	if err := r.SetNote(bctx, "HEAD", "v2"); err != nil {
		t.Fatal(err)
	}
	if n, _ := r.Notes(bctx, "HEAD"); n != "v2" {
		t.Fatalf("got %q", n)
	}
	if err := r.SetNote(bctx, "HEAD", "  \n"); err == nil {
		t.Fatal("blank note accepted")
	}
	if err := r.RemoveNote(bctx, "HEAD"); err != nil {
		t.Fatal(err)
	}
	if n, _ := r.Notes(bctx, "HEAD"); n != "" {
		t.Fatalf("got %q", n)
	}
	if err := r.RemoveNote(bctx, "HEAD"); err != nil {
		t.Fatalf("second remove: %v", err)
	}
	if err := r.SetNote(bctx, "-x", "a"); err == nil {
		t.Fatal("option-like revision accepted")
	}
}

func TestContainedIn(t *testing.T) {
	r := newTestRepo(t)
	c1 := commitFile(t, r, "a.txt", "1\n", "c1")
	if c, err := r.ContainedIn(bctx, c1); err != nil || c.NearestTag != "" || c.Tags == nil {
		t.Fatalf("no tags: %+v %v", c, err)
	}
	mustGit(t, r, "tag", "v0")
	c2 := commitFile(t, r, "a.txt", "2\n", "c2")
	mustGit(t, r, "branch", "feat")
	c3 := commitFile(t, r, "a.txt", "3\n", "c3")
	mustGit(t, r, "update-ref", "refs/remotes/origin/main", c3)
	mustGit(t, r, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")

	var c Containment
	c, err := r.ContainedIn(bctx, c2)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(c.Branches, []string{"feat", "main"}) || !reflect.DeepEqual(c.Remotes, []string{"origin/main"}) ||
		c.Tags == nil || len(c.Tags) != 0 || c.NearestTag != "v0" || c.Distance != 1 {
		t.Fatalf("got %+v", c)
	}
	c, err = r.ContainedIn(bctx, c1)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(c.Tags, []string{"v0"}) || c.Distance != 0 || c.NearestTag != "v0" {
		t.Fatalf("got %+v", c)
	}
}
