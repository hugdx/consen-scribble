// Package askpass answers ssh SSH_ASKPASS prompts through the application UI.
package askpass

import (
	"regexp"
	"strings"
)

// Kind is the category of an ssh askpass prompt.
type Kind string

const (
	KindPassphrase Kind = "passphrase"
	KindHostKey    Kind = "hostkey"
	KindGeneric    Kind = "generic"
)

var passphrasePrompt = regexp.MustCompile(`(?s)^Enter passphrase for (?:key '(.*)'|"(.*)"):\s*$`)

// Classify determines the kind of prompt. For KindPassphrase it also returns
// the path of the key being unlocked; otherwise keyPath is empty.
func Classify(prompt string) (kind Kind, keyPath string) {
	if m := passphrasePrompt.FindStringSubmatch(prompt); m != nil {
		if m[1] != "" {
			return KindPassphrase, m[1]
		}
		return KindPassphrase, m[2]
	}
	if strings.Contains(prompt, "continue connecting (yes/no") {
		return KindHostKey, ""
	}
	return KindGeneric, ""
}
