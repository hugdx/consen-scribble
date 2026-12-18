package git

import (
	"context"
	"strconv"
	"strings"
)

// ReflogEntry is one line of a reference's reflog.
type ReflogEntry struct {
	Selector  string `json:"selector"` // HEAD@{3}
	Hash      string `json:"hash"`
	ShortHash string `json:"shortHash"`
	Action    string `json:"action"` // %gs, e.g. "reset: moving to HEAD~1"
	Time      int64  `json:"time"`   // reflog entry time, unix seconds
	Subject   string `json:"subject"`
}

// Reflog lists the reflog of ref ("" = HEAD), skipping skip entries. limit <= 0
// means 500; at most 1000 entries are returned.
func (r *Runner) Reflog(ctx context.Context, ref string, skip, limit int) ([]ReflogEntry, error) {
	name := ref
	if name == "" {
		name = "HEAD"
	}
	if err := checkRev(name); err != nil {
		return nil, err
	}
	if skip < 0 {
		skip = 0
	}
	if limit <= 0 {
		limit = 500
	}
	if limit > 1000 {
		limit = 1000
	}
	out, err := r.Run(ctx, nil, "log", "-g", "--no-show-signature", "--date=unix",
		"--format=%H%x00%h%x00%gd%x00%gs%x00%s", "--skip="+strconv.Itoa(skip), "-n", strconv.Itoa(limit), name, "--")
	if err != nil {
		return nil, cancelled(ctx, err)
	}
	res := []ReflogEntry{}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Split(line, "\x00")
		if len(f) != 5 {
			continue
		}
		e := ReflogEntry{
			Selector:  name + "@{" + strconv.Itoa(skip+len(res)) + "}",
			Hash:      f[0],
			ShortHash: f[1],
			Action:    f[3],
			Subject:   f[4],
		}
		// With --date=unix %gd is <ref>@{<unix time>}.
		if i := strings.LastIndex(f[2], "@{"); i >= 0 {
			e.Time, _ = strconv.ParseInt(strings.TrimSuffix(f[2][i+2:], "}"), 10, 64)
		}
		res = append(res, e)
	}
	return res, nil
}
