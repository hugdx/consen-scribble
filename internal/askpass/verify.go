package askpass

import (
	"crypto/x509"
	"errors"
	"os"
	"strings"

	"golang.org/x/crypto/ssh"
)

// VerifyResult is the outcome of checking a passphrase against a key file.
type VerifyResult int

const (
	// VerifyOK means the passphrase decrypts the key.
	VerifyOK VerifyResult = iota
	// VerifyWrong means the key was understood and the passphrase is incorrect.
	VerifyWrong
	// VerifyUnknown means the check could not be made (unreadable file,
	// unsupported key format, ...).
	VerifyUnknown
)

// Verify checks passphrase against the private key at keyPath.
func Verify(keyPath, passphrase string) VerifyResult {
	data, err := os.ReadFile(keyPath)
	if err != nil {
		return VerifyUnknown
	}
	_, err = ssh.ParseRawPrivateKeyWithPassphrase(data, []byte(passphrase))
	if err == nil {
		return VerifyOK
	}
	if errors.Is(err, x509.IncorrectPasswordError) {
		return VerifyWrong
	}
	return VerifyUnknown
}

// Verifiable reports whether keyPath is an encrypted key in a format that
// Verify can check.
func Verifiable(keyPath string) bool {
	data, err := os.ReadFile(keyPath)
	if err != nil {
		return false
	}
	_, err = ssh.ParseRawPrivateKey(data)
	var missing *ssh.PassphraseMissingError
	if !errors.As(err, &missing) {
		return false
	}
	return missing.PublicKey == nil || checkableKeyType(missing.PublicKey.Type())
}

// checkableKeyType reports whether Verify can decrypt and parse keys of the
// given type. Security-key (sk-*) and DSA keys are not fully parsed by
// x/crypto, so a passphrase for them could never be confirmed.
func checkableKeyType(keyType string) bool {
	return !strings.HasPrefix(keyType, "sk-") && keyType != ssh.KeyAlgoDSA
}
