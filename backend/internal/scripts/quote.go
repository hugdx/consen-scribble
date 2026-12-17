package scripts

import "strings"

// QuotePOSIX quotes v for /bin/sh: single quotes, each ' written as '\”.
// Shell-mode scripts no longer use it (values travel in the environment); it
// is kept for callers that build an sh command line by hand.
func QuotePOSIX(v string) string {
	return "'" + strings.ReplaceAll(v, "'", `'\''`) + "'"
}

// psQuotes are the characters PowerShell reads as single quotes.
const psQuotes = "'‘’‚‛"

// QuotePowerShell quotes v as a PowerShell single-quoted string. PowerShell
// treats ' and the four typographic single quotes alike, so each is doubled.
func QuotePowerShell(v string) string {
	var b strings.Builder
	b.WriteByte('\'')
	for _, r := range v {
		b.WriteRune(r)
		if strings.ContainsRune(psQuotes, r) {
			b.WriteRune(r)
		}
	}
	b.WriteByte('\'')
	return b.String()
}
