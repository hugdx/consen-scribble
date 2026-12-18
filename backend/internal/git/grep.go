package git

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
)

// MaxGrepHits caps the number of hits GrepFiles returns.
const MaxGrepHits = 1000

// maxGrepBytes caps the raw `git grep` output that is read.
const maxGrepBytes = 4 << 20

// GrepFiles searches the content of tracked files at rev ("" = the working
// tree) with `git grep`. Binary files are skipped. Hits come in git's order.
func (r *Runner) GrepFiles(ctx context.Context, rev, pattern string, o GrepOptions) (GrepResult, error) {
	res := GrepResult{Hits: []GrepHit{}}
	if pattern == "" {
		return res, fmt.Errorf("empty search pattern")
	}
	args := []string{"grep", "-z", "-n", "-I", "--no-color", "--no-column"}
	if o.IgnoreCase {
		args = append(args, "-i")
	}
	if o.Regex {
		args = append(args, "-E")
	} else {
		args = append(args, "-F")
	}
	args = append(args, "-e", pattern)
	prefix := ""
	if rev != "" {
		if err := checkRev(rev); err != nil {
			return res, err
		}
		args = append(args, rev)
		prefix = rev + ":"
	}
	args = append(args, "--")
	out, cut, err := r.runCapped(ctx, maxGrepBytes, true, args...)
	if err != nil {
		return res, err
	}
	res.Truncated = cut
	for len(out) > 0 {
		// Record: path NUL line NUL text LF. A record cut by the byte cap is dropped.
		i := bytes.IndexByte(out, 0)
		if i < 0 {
			break
		}
		j := bytes.IndexByte(out[i+1:], 0)
		if j < 0 {
			break
		}
		j += i + 1
		k := bytes.IndexByte(out[j+1:], '\n')
		if k < 0 {
			break
		}
		k += j + 1
		if len(res.Hits) >= MaxGrepHits {
			res.Truncated = true
			break
		}
		line, _ := strconv.Atoi(string(out[i+1 : j]))
		path := string(out[:i])
		if prefix != "" && len(path) >= len(prefix) && path[:len(prefix)] == prefix {
			path = path[len(prefix):]
		}
		res.Hits = append(res.Hits, GrepHit{Path: path, Line: line, Text: string(out[j+1 : k])})
		out = out[k+1:]
	}
	return res, nil
}
