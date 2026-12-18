package gittests

import (
	"context"
	"errors"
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
		"ssh://:pw@h/x":                              "ssh://:***@h/x",
		"https://u:p@ss@h/x":                         "https://***@h/x",
		"https://u:p@[::1]:8080/x":                   "https://***@[::1]:8080/x",
		"https://u:p%40ss@h/x":                       "https://***@h/x",
		"https://h/a@b/c":                            "https://h/a@b/c",
		"a https://u:p@h/x and ssh://g:q@h2/y b":     "a https://***@h/x and ssh://g:***@h2/y b",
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
	// git prints the raw argument on stderr (not stripped by git itself).
	_, err = r.Run(ctx, nil, "merge", "https://u:s3cret@h/x")
	var ge *Error
	if !errors.As(err, &ge) {
		t.Fatalf("merge err = %v", err)
	}
	if strings.Contains(err.Error(), "s3cret") {
		t.Errorf("Error() leaks: %q", err.Error())
	}
	// Only this check depends on git echoing the argument on stderr.
	if strings.Contains(ge.Stderr, "s3cret") && !strings.Contains(err.Error(), "https://***@h/x") {
		t.Errorf("Error() = %q", err.Error())
	}

	// R10: operation output shown in toasts is redacted too.
	res, err := r.Merge(ctx, MergeOptions{Branch: "https://u:s3cret@h/x"})
	if strings.Contains(res.Output, "s3cret") || (err != nil && strings.Contains(err.Error(), "s3cret")) {
		t.Errorf("merge leaked: output=%q err=%v", res.Output, err)
	}
	if err == nil && res.Output == "" {
		t.Error("merge produced neither error nor output")
	}

	// RunStream and StreamLines progress lines are redacted.
	var lines, prog []string
	_ = r.RunStream(ctx, func(l string) { lines = append(lines, l) }, "merge", "https://u:s3cret@h/x")
	if j := strings.Join(lines, "\n"); strings.Contains(j, "s3cret") || !strings.Contains(j, "https://***@h/x") {
		t.Errorf("RunStream lines = %v", lines)
	}
	err = r.StreamLines(ctx, nil, func(string) error { return nil }, func(l string) { prog = append(prog, l) }, "merge", "https://u:s3cret@h/x")
	if j := strings.Join(prog, "\n"); strings.Contains(j, "s3cret") || !strings.Contains(j, "https://***@h/x") {
		t.Errorf("StreamLines progress = %v", prog)
	}
	if err == nil || strings.Contains(err.Error(), "s3cret") {
		t.Errorf("StreamLines err = %v", err)
	}
}
