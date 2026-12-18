package git

import "regexp"

var percentRe = regexp.MustCompile(`(\d{1,3})%`)

// ParsePercent extracts the percentage from a git progress line such as
// "Receiving objects:  45% (450/1000)". It returns -1 when the line has none
// (or the value is above 100).
func ParsePercent(line string) int {
	m := percentRe.FindStringSubmatch(line)
	if m == nil {
		return -1
	}
	n := 0
	for _, c := range m[1] {
		n = n*10 + int(c-'0')
	}
	if n > 100 {
		return -1
	}
	return n
}
