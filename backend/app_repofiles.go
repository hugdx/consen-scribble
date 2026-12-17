package main

import (
	"consen-scribble/internal/git"
	"consen-scribble/internal/templates"
)

func (a *App) ReadRepoFile(kind string) (git.RepoFile, error) {
	r, err := a.repo()
	if err != nil {
		return git.RepoFile{}, err
	}
	return r.ReadRepoFile(a.ctx, kind)
}

func (a *App) WriteRepoFile(kind, content, original string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.WriteRepoFile(a.ctx, kind, content, original)
}

func (a *App) GitignoreTemplates() []string { return templates.GitignoreNames() }

func (a *App) GitignoreTemplate(name string) (string, error) { return templates.Gitignore(name) }
