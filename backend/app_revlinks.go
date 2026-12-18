package main

import (
	"encoding/json"
	"sync"

	"consen-scribble/internal/revlinks"
	"consen-scribble/internal/settings"
)

// revlinkCache keeps the last compiled rule set, keyed by the rules and the
// web address they were compiled for.
var revlinkCache struct {
	mu  sync.Mutex
	key string
	set *revlinks.Set
}

func compileRevlinks(rules []settings.LinkRule, web string) (*revlinks.Set, error) {
	kb, _ := json.Marshal([]any{rules, web})
	key := string(kb)
	revlinkCache.mu.Lock()
	defer revlinkCache.mu.Unlock()
	if revlinkCache.set != nil && revlinkCache.key == key {
		return revlinkCache.set, nil
	}
	set, err := revlinks.Compile(rules, web)
	if err != nil {
		return nil, err
	}
	revlinkCache.key, revlinkCache.set = key, set
	return set, nil
}

// repoWebURL is the default hosted remote's web address; "" when no repository
// is open or it has no hosted remote.
func (a *App) repoWebURL() string {
	d, err := a.DefaultHostedRemote()
	if err != nil || !d.Found {
		return ""
	}
	return d.Remote.Repo.WebURL
}

// RevisionLinks splits text (a commit message) into plain and linked segments
// using the effective rules: the global ones and those of the open repository.
// Settings are only peeked at; a damaged file is left in place.
func (a *App) RevisionLinks(text string) ([]revlinks.Segment, error) {
	f, _ := a.settings.Peek()
	rules := f.Integrations.RevisionLinks
	if r, err := a.repo(); err == nil {
		if loc, err := r.Location(a.ctx); err == nil {
			rules = revlinks.Effective(rules, settings.PeekRepoIntegrations(loc.CommonDir).RevisionLinks)
		} else {
			rules = revlinks.Effective(rules, nil)
		}
	} else {
		rules = revlinks.Effective(rules, nil)
	}
	set, err := compileRevlinks(rules, a.repoWebURL())
	if err != nil {
		return nil, err
	}
	return set.Segments(text), nil
}

// TestRevisionLinks matches text against rules as given (the Settings "Test"
// box), with {RepoWebUrl} of the open repository.
func (a *App) TestRevisionLinks(rules []settings.LinkRule, text string) ([]revlinks.Segment, error) {
	set, err := compileRevlinks(rules, a.repoWebURL())
	if err != nil {
		return nil, err
	}
	return set.Segments(text), nil
}
