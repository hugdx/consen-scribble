package gittests

import (
	. "consen-scribble/internal/git"

	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func TestBlob(t *testing.T) {
	r := newTestRepo(t)
	writeFile(t, r, "img.png", "\x89PNG\x00\x01")
	writeFile(t, r, "ố -x.bin", "\x00z")
	mustGit(t, r, "add", "-A")
	mustGit(t, r, "commit", "-q", "-m", "c1")
	writeFile(t, r, "img.png", "\x89PNG\x00\x02\x03")

	b, err := r.Blob(bctx, "HEAD", "img.png", true)
	if err != nil || !b.Exists || b.Size != 6 {
		t.Fatalf("HEAD blob = %+v, %v", b, err)
	}
	if raw, err := base64.StdEncoding.DecodeString(b.Base64); err != nil || string(raw) != "\x89PNG\x00\x01" {
		t.Fatalf("base64 mismatch: %q %v", raw, err)
	}
	if b, err = r.Blob(bctx, ":", "img.png", false); err != nil || b.Size != 6 || b.Base64 != "" {
		t.Fatalf("index blob = %+v, %v", b, err)
	}
	if b, err = r.Blob(bctx, "", "img.png", true); err != nil || !b.Exists || b.Size != 7 {
		t.Fatalf("worktree blob = %+v, %v", b, err)
	}
	if b, err = r.Blob(bctx, "HEAD", "missing.png", true); err != nil || b.Exists {
		t.Fatalf("missing blob = %+v, %v", b, err)
	}
	if b, err = r.Blob(bctx, "HEAD", "ố -x.bin", true); err != nil || b.Size != 2 {
		t.Fatalf("unicode blob = %+v, %v", b, err)
	}
	if MaxBlobData != 16<<20 {
		t.Fatalf("MaxBlobData = %d", MaxBlobData)
	}
	if _, err = r.Blob(bctx, "", "../x", false); err == nil {
		t.Fatal("expected error for ../x")
	}
	if _, err = r.Blob(bctx, "-x", "img.png", false); err == nil {
		t.Fatal("expected error for option-like rev")
	}
}

func TestBlobSymlinkDirEscape(t *testing.T) {
	r := newTestRepo(t)
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(r.Dir, "linkdir")); err != nil {
		t.Skip("symlinks unavailable")
	}
	b, err := r.Blob(bctx, "", "linkdir/secret", true)
	if err != nil || b.Base64 != "" {
		t.Fatalf("escaped: %+v, %v", b, err)
	}
}
