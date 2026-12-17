package askpasstests

import (
	. "consen-scribble/internal/askpass"

	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func keygen(t *testing.T, path, pass string) {
	t.Helper()
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", pass, "-f", path).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v: %s", err, out)
	}
}

func TestVerify(t *testing.T) {
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen not in PATH")
	}
	dir := t.TempDir()
	enc := filepath.Join(dir, "enc")
	plain := filepath.Join(dir, "plain")
	garbage := filepath.Join(dir, "garbage")
	keygen(t, enc, "secret")
	keygen(t, plain, "")
	if err := os.WriteFile(garbage, []byte("not a key at all"), 0o600); err != nil {
		t.Fatal(err)
	}

	if got := Verify(enc, "secret"); got != VerifyOK {
		t.Errorf("correct passphrase: got %v, want VerifyOK", got)
	}
	if got := Verify(enc, "nope"); got != VerifyWrong {
		t.Errorf("wrong passphrase: got %v, want VerifyWrong", got)
	}
	if got := Verify(filepath.Join(dir, "missing"), "x"); got != VerifyUnknown {
		t.Errorf("missing file: got %v, want VerifyUnknown", got)
	}
	if got := Verify(garbage, "x"); got != VerifyUnknown {
		t.Errorf("garbage file: got %v, want VerifyUnknown", got)
	}
	if !Verifiable(enc) {
		t.Error("Verifiable(enc) = false, want true")
	}
	if Verifiable(plain) {
		t.Error("Verifiable(plain) = true, want false")
	}
	if Verifiable(garbage) {
		t.Error("Verifiable(garbage) = true, want false")
	}
}

func TestCheckableKeyType(t *testing.T) {
	for typ, want := range map[string]bool{
		"ssh-ed25519":                        true,
		"ssh-rsa":                            true,
		"ecdsa-sha2-nistp256":                true,
		"ssh-dss":                            false,
		"sk-ssh-ed25519@openssh.com":         false,
		"sk-ecdsa-sha2-nistp256@openssh.com": false,
	} {
		if got := CheckableKeyType(typ); got != want {
			t.Errorf("CheckableKeyType(%q) = %v, want %v", typ, got, want)
		}
	}
}
