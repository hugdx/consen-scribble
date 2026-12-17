package buildserver

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"consen-scribble/internal/netclient"
)

const jenkinsTree = "builds[number,url,result,inProgress,building,timestamp,duration,displayName,actions[lastBuiltRevision[SHA1]]]{0,100}"

type jenkinsJob struct {
	c    *netclient.Client
	base string
	job  string
	auth netclient.Auth
}

// NewJenkins lists the builds of one Jenkins job (a/b is the job b in the
// folder a). baseURL is the server address.
func NewJenkins(c *netclient.Client, baseURL, job string, auth netclient.Auth) Provider {
	return &jenkinsJob{c: c, base: trimSlash(baseURL), job: job, auth: auth}
}

// JenkinsJobPath turns "a/b" into "/job/a/job/b", escaping each segment.
func JenkinsJobPath(job string) string {
	var sb strings.Builder
	for _, seg := range strings.Split(job, "/") {
		if seg == "" {
			continue
		}
		sb.WriteString("/job/" + url.PathEscape(seg))
	}
	return sb.String()
}

func (j *jenkinsJob) Label() string { return fmt.Sprintf("Jenkins (%s)", j.job) }

type jkBuild struct {
	Number     int64   `json:"number"`
	URL        string  `json:"url"`
	Result     *string `json:"result"`
	InProgress bool    `json:"inProgress"`
	Building   bool    `json:"building"`
	Timestamp  int64   `json:"timestamp"` // milliseconds
	Duration   int64   `json:"duration"`  // milliseconds
	Actions    []struct {
		Revision *struct {
			SHA1 string `json:"SHA1"`
		} `json:"lastBuiltRevision"`
	} `json:"actions"`
}

func (j *jenkinsJob) Recent(ctx context.Context) ([]Build, error) {
	var page struct {
		Builds []jkBuild `json:"builds"`
	}
	u := j.base + JenkinsJobPath(j.job) + "/api/json?" + url.Values{"tree": {jenkinsTree}}.Encode()
	if err := getJSON(ctx, j.c, u, j.auth, &page); err != nil {
		return nil, err
	}
	out := make([]Build, 0, len(page.Builds))
	for _, b := range page.Builds {
		hash := ""
		for _, a := range b.Actions {
			if a.Revision != nil && a.Revision.SHA1 != "" {
				hash = cleanHash(a.Revision.SHA1)
				break // the first revision is the one that counts
			}
		}
		if hash == "" {
			continue
		}
		running := b.InProgress || b.Building
		result := ""
		if b.Result != nil {
			result = *b.Result
		}
		st, desc := jenkinsState(result, running)
		var finished int64
		if !running && b.Timestamp > 0 && b.Duration > 0 {
			finished = (b.Timestamp + b.Duration) / 1000
		}
		out = append(out, Build{
			ID: "build-" + strconv.FormatInt(b.Number, 10), Name: j.job, Group: j.job, Hash: hash, State: st,
			Description: desc, URL: safeURL(b.URL), Started: b.Timestamp / 1000, Finished: finished,
		})
	}
	return out, nil
}

// ForCommit filters the job's recent builds, fetched fresh.
func (j *jenkinsJob) ForCommit(ctx context.Context, hash string) ([]Build, error) {
	if !hexHash.MatchString(hash) {
		return nil, fmt.Errorf("invalid commit %q", hash)
	}
	all, err := j.Recent(ctx)
	if err != nil {
		return nil, err
	}
	return forHash(all, hash), nil
}

func jenkinsState(result string, inProgress bool) (State, string) {
	if inProgress {
		return Running, "Running"
	}
	switch result {
	case "SUCCESS":
		return Success, "Success"
	case "FAILURE":
		return Failure, "Failure"
	case "UNSTABLE":
		return Failure, "Unstable"
	case "ABORTED":
		return Cancelled, "Aborted"
	case "NOT_BUILT":
		return Skipped, "Not built"
	}
	return Unknown, result
}
