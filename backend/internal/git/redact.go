package git

import "regexp"

var (
	// http(s)/ftp(s): the whole userinfo is replaced, because a token is
	// often sent as the user name.
	reWebUserinfo = regexp.MustCompile(`(?i)\b((?:https?|ftps?)://)[^/\s@'"]+@`)
	// other schemes: only the password is replaced (ssh://git:pw@h).
	reOtherPassword = regexp.MustCompile(`(?i)\b([a-z][a-z0-9+.-]*://)([^/\s:@'"]+):[^/\s@'"]*@`)
)

// RedactURL hides credentials embedded in URLs inside s.
func RedactURL(s string) string {
	s = reWebUserinfo.ReplaceAllString(s, "${1}***@")
	return reOtherPassword.ReplaceAllString(s, "${1}${2}:***@")
}
