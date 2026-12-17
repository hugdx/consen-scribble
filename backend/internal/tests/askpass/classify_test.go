package askpasstests

import (
	"testing"

	. "consen-scribble/internal/askpass"
)

func TestClassify(t *testing.T) {
	hostKeyPrompt := "The authenticity of host 'github.com (140.82.112.3)' can't be established.\n" +
		"ED25519 key fingerprint is SHA256:abc.\n" +
		"This key is not known by any other names.\n" +
		"Are you sure you want to continue connecting (yes/no/[fingerprint])? "

	tests := []struct {
		name     string
		prompt   string
		wantKind Kind
		wantPath string
	}{
		{"passphrase", "Enter passphrase for key '/home/u/.ssh/id_ed25519': ", KindPassphrase, "/home/u/.ssh/id_ed25519"},
		{"path with spaces", "Enter passphrase for key '/home/u/my keys/id rsa': ", KindPassphrase, "/home/u/my keys/id rsa"},
		{"path with quote", "Enter passphrase for key '/tmp/it's': ", KindPassphrase, "/tmp/it's"},
		{"ssh-keygen style", "Enter passphrase for \"/tmp/k\": ", KindPassphrase, "/tmp/k"},
		{"host key", hostKeyPrompt, KindHostKey, ""},
		{"password", "git@github.com's password: ", KindGeneric, ""},
		{"username", "Username for 'https://github.com': ", KindGeneric, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kind, path := Classify(tt.prompt)
			if kind != tt.wantKind || path != tt.wantPath {
				t.Errorf("Classify(%q) = (%q, %q), want (%q, %q)", tt.prompt, kind, path, tt.wantKind, tt.wantPath)
			}
		})
	}
}
