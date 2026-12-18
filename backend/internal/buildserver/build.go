// Package buildserver reports the state of CI builds. A Provider lists recent
// builds (or the builds of one commit); one shared aggregation turns them into
// a status per commit, and Service caches the lists so a window full of commits
// costs one request per provider per minute.
package buildserver

import (
	"context"
	"fmt"
	"strings"

	"consen-scribble/internal/netclient"
)

// State is the outcome of a build.
type State string

const (
	Success   State = "success"
	Failure   State = "failure"
	Running   State = "running"
	Pending   State = "pending"
	Cancelled State = "cancelled"
	Skipped   State = "skipped"
	Unknown   State = "unknown"
)

// RecentLimit is the most builds a provider's Recent list returns.
const RecentLimit = 100

// Build is one run of a pipeline for one commit. Started and Finished are Unix
// seconds, 0 when unknown.
type Build struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Hash        string `json:"hash"`
	State       State  `json:"state"`
	Description string `json:"description"`
	URL         string `json:"url"`
	Started     int64  `json:"started"`
	Finished    int64  `json:"finished"`
	// Group names the pipeline a run belongs to: a newer run of the same
	// Group supersedes an older one. Empty means Name.
	Group string `json:"-"`
}

// Status is the combined state of the builds of one commit.
type Status struct {
	State   State  `json:"state"`
	Summary string `json:"summary"`
	URL     string `json:"url"`
	Count   int    `json:"count"`
}

// Provider reads builds from one CI server. Both methods are cancellable and
// make requests only when called.
type Provider interface {
	Label() string
	// Recent lists the newest builds, newest first, at most RecentLimit.
	Recent(ctx context.Context) ([]Build, error)
	// ForCommit lists the builds of one commit.
	ForCommit(ctx context.Context, hash string) ([]Build, error)
}

// precedence orders the states from most to least important for a commit.
var precedence = []State{Failure, Running, Pending, Cancelled, Success, Skipped, Unknown}

// summaryOrder is the fixed order of the counts in Status.Summary.
var summaryOrder = []struct {
	state State
	word  string
}{
	{Success, "succeeded"}, {Failure, "failed"}, {Running, "running"}, {Pending, "pending"},
	{Cancelled, "cancelled"}, {Skipped, "skipped"}, {Unknown, "unknown"},
}

// Aggregate combines the builds of one commit. Per (hash, Group, or Name when
// the Group is empty) only the
// newest build counts: the largest Started, and among equal ones the later in
// the list.
func Aggregate(builds []Build) Status {
	type key struct{ hash, group string }
	newest := map[key]int{}
	order := []key{}
	for i, b := range builds {
		g := b.Group
		if g == "" {
			g = b.Name
		}
		k := key{strings.ToLower(b.Hash), g}
		j, ok := newest[k]
		if !ok {
			order = append(order, k)
			newest[k] = i
		} else if b.Started >= builds[j].Started {
			newest[k] = i
		}
	}
	if len(order) == 0 {
		return Status{State: Unknown}
	}
	counts := map[State]int{}
	for _, k := range order {
		counts[normState(builds[newest[k]].State)]++
	}
	st := Status{State: Unknown, Count: len(order)}
	for _, s := range precedence {
		if counts[s] > 0 {
			st.State = s
			break
		}
	}
	var parts []string
	for _, o := range summaryOrder {
		if n := counts[o.state]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, o.word))
		}
	}
	st.Summary = strings.Join(parts, ", ")
	if len(order) == 1 {
		st.URL = builds[newest[order[0]]].URL
	}
	return st
}

func normState(s State) State {
	for _, p := range precedence {
		if s == p {
			return s
		}
	}
	return Unknown
}

// StatusesFrom derives one Status per requested hash from a list of builds.
// Hashes without builds are absent; the map is never nil.
func StatusesFrom(builds []Build, hashes []string) map[string]Status {
	by := map[string][]Build{}
	for _, b := range builds {
		h := strings.ToLower(b.Hash)
		by[h] = append(by[h], b)
	}
	out := map[string]Status{}
	for _, h := range hashes {
		if bs := by[strings.ToLower(h)]; len(bs) > 0 {
			out[h] = Aggregate(bs)
		}
	}
	return out
}

// getJSON reads one JSON document through the shared client; the credential
// goes only to its own origin (netclient enforces that).
func getJSON(ctx context.Context, c *netclient.Client, u string, auth netclient.Auth, out any) error {
	_, err := c.JSON(ctx, netclient.Request{URL: u, Auth: auth, MaxBytes: 4 << 20}, out)
	return err
}

// cleanHash lower-cases a hash a server returned, or "" when it is not hex.
func cleanHash(h string) string {
	if !hexHash.MatchString(h) {
		return ""
	}
	return strings.ToLower(h)
}

// forHash keeps the builds of one commit. The comparison is the exact hash,
// lower-case: callers pass full hashes, and a prefix could match two commits.
func forHash(builds []Build, hash string) []Build {
	h := strings.ToLower(hash)
	out := []Build{}
	for _, b := range builds {
		if b.Hash == h {
			out = append(out, b)
		}
	}
	return out
}
