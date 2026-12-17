package main

import "consen-scribble/internal/git"

// AuthorStats counts commits per author.
func (a *App) AuthorStats(all, noMerges bool) ([]git.AuthorCount, error) {
	r, err := a.repo()
	if err != nil {
		return []git.AuthorCount{}, err
	}
	res, err := r.AuthorStats(a.ctx, all, noMerges)
	if res == nil {
		res = []git.AuthorCount{}
	}
	return res, err
}

// LinesByLanguage counts lines of tracked files per language.
func (a *App) LinesByLanguage(opts git.LinesOptions) ([]git.LanguageLines, error) {
	r, err := a.repo()
	if err != nil {
		return []git.LanguageLines{}, err
	}
	res, err := r.LinesByLanguage(a.ctx, opts)
	if res == nil {
		res = []git.LanguageLines{}
	}
	return res, err
}

// Impact aggregates commits and changed lines per author over time; a cancellable operation.
func (a *App) Impact(opID string, opts git.ImpactOptions) (git.ImpactData, error) {
	r, err := a.repo()
	if err != nil {
		return git.ImpactData{Buckets: []int64{}, Authors: []git.ImpactAuthor{}}, err
	}
	ctx, onLine, finish := a.beginOp(opID)
	res, err := r.Impact(ctx, opts, onLine)
	if res.Buckets == nil {
		res.Buckets = []int64{}
	}
	if res.Authors == nil {
		res.Authors = []git.ImpactAuthor{}
	}
	return res, finish(err)
}

// ReleaseNotes lists the commits between two revisions.
func (a *App) ReleaseNotes(from, to string, noMerges bool) (git.ReleaseNotesResult, error) {
	r, err := a.repo()
	if err != nil {
		return git.ReleaseNotesResult{Lines: []git.ReleaseLine{}}, err
	}
	res, err := r.ReleaseNotes(a.ctx, from, to, noMerges)
	if res.Lines == nil {
		res.Lines = []git.ReleaseLine{}
	}
	return res, err
}

// LatestTag returns the nearest tag reachable from HEAD, or "".
func (a *App) LatestTag() (string, error) {
	r, err := a.repo()
	if err != nil {
		return "", err
	}
	return r.LatestTag(a.ctx)
}
