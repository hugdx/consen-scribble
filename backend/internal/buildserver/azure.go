package buildserver

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"consen-scribble/internal/netclient"
)

type azurePipelines struct {
	c       *netclient.Client
	org     string
	project string
	defs    []int
	auth    netclient.Auth
}

// NewAzure lists the builds of an Azure DevOps project. orgURL is the
// organization address (https://dev.azure.com/org); definitions narrows the
// list to those pipeline ids (none = all).
func NewAzure(c *netclient.Client, orgURL, project string, definitions []int, auth netclient.Auth) Provider {
	return &azurePipelines{c: c, org: trimSlash(orgURL), project: project, defs: definitions, auth: auth}
}

func (a *azurePipelines) Label() string { return fmt.Sprintf("Azure Pipelines (%s)", a.project) }

type azBuild struct {
	ID            int64  `json:"id"`
	BuildNumber   string `json:"buildNumber"`
	Status        string `json:"status"`
	Result        string `json:"result"`
	SourceVersion string `json:"sourceVersion"`
	QueueTime     string `json:"queueTime"`
	StartTime     string `json:"startTime"`
	FinishTime    string `json:"finishTime"`
	Definition    struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"definition"`
	Links struct {
		Web struct {
			Href string `json:"href"`
		} `json:"web"`
	} `json:"_links"`
}

func (a *azurePipelines) Recent(ctx context.Context) ([]Build, error) {
	q := url.Values{"api-version": {"7.1"}, "$top": {strconv.Itoa(RecentLimit)}, "queryOrder": {"queueTimeDescending"}}
	if len(a.defs) > 0 {
		ids := make([]string, len(a.defs))
		for i, d := range a.defs {
			ids[i] = strconv.Itoa(d)
		}
		q.Set("definitions", strings.Join(ids, ","))
	}
	var page struct {
		Value []azBuild `json:"value"`
	}
	u := a.org + "/" + url.PathEscape(a.project) + "/_apis/build/builds?" + q.Encode()
	if err := getJSON(ctx, a.c, u, a.auth, &page); err != nil {
		return nil, err
	}
	out := make([]Build, 0, len(page.Value))
	for _, b := range page.Value {
		hash := cleanHash(b.SourceVersion)
		if hash == "" {
			continue
		}
		st := azureState(b.Status, b.Result)
		started := unix(b.StartTime)
		if started == 0 {
			started = unix(b.QueueTime)
		}
		desc := b.Result
		if desc == "" {
			desc = b.Status
		}
		var finished int64
		if b.Status == "completed" {
			finished = unix(b.FinishTime)
		}
		out = append(out, Build{
			ID: "build-" + strconv.FormatInt(b.ID, 10), Name: b.Definition.Name + " " + b.BuildNumber,
			Hash: hash, Group: azGroup(b.Definition.ID), State: st, Description: desc, URL: safeURL(b.Links.Web.Href),
			Started: started, Finished: finished,
		})
	}
	return out, nil
}

// ForCommit filters a fresh list: the API has no commit filter.
func (a *azurePipelines) ForCommit(ctx context.Context, hash string) ([]Build, error) {
	if !hexHash.MatchString(hash) {
		return nil, fmt.Errorf("invalid commit %q", hash)
	}
	all, err := a.Recent(ctx)
	if err != nil {
		return nil, err
	}
	return forHash(all, hash), nil
}

func azureState(status, result string) State {
	switch status {
	case "inProgress", "cancelling":
		return Running
	case "notStarted", "postponed":
		return Pending
	case "completed":
		switch result {
		case "succeeded":
			return Success
		case "partiallySucceeded", "failed":
			return Failure
		case "canceled":
			return Cancelled
		}
	}
	return Unknown
}

// azGroup is the definition id; without one the Name is used instead.
func azGroup(id int64) string {
	if id <= 0 {
		return ""
	}
	return "definition-" + strconv.FormatInt(id, 10)
}
