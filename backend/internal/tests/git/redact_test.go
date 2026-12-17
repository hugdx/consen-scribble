package gittests

import (
	"context"
	"strings"
	"testing"

	. "consen-scribble/internal/git"
)

func TestRedactURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://user:pw@host/x":                     "https://***@host/x",
		"https://token@github.com/o/r":               "https://***@github.com/o/r",
		"HTTP://u:p@h":                               "HTTP://***@h",
		"ssh://git:pw@host/x":                        "ssh://git:***@host/x",
		"ssh://git@host/x":                           "ssh://git@host/x",
		"git@github.com:o/r.git":                     "git@github.com:o/r.git",
		"fatal: unable to access 'http://a:b@h/': x": "fatal: unable to access 'http://***@h/': x",
		"https://h/p@x":                              "https://h/p@x",
		"no url":                                     "no url",
	} {
		if got := RedactURL(in); got != want {
			t.Errorf("RedactURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestErrorRedactsCredentials(t *testing.T) {
	r := oneCommit(t)
	ctx := context.Background()
	_, err := r.Run(ctx, nil, "ls-remote", "https://user:s3cret@127.0.0.1:1/x.git")
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), "s3cret") || !strings.Contains(err.Error(), "https://***@127.0.0.1:1/x.git") {
		t.Errorf("error = %q", err.Error())
	}

	// R10: operation output shown in toasts is redacted too.
	res, err := r.Merge(ctx, MergeOptions{Branch: "https://u:s3cret@h/x"})
	if strings.Contains(res.Output, "s3cret") || (err != nil && strings.Contains(err.Error(), "s3cret")) {
		t.Errorf("merge leaked: output=%q err=%v", res.Output, err)
	}
	if err == nil && res.Output == "" {
		t.Error("merge produced neither error nor output")
	}

	// RunStream lines are redacted.
	var lines []string
	_ = r.RunStream(ctx, func(l string) { lines = append(lines, l) }, "ls-remote", "https://user:s3cret@127.0.0.1:1/x.git")
	if strings.Contains(strings.Join(lines, "\n"), "s3cret") {
		t.Errorf("RunStream leaked: %v", lines)
	}
}
