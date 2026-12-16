package git

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ListTags returns tags with the peeled commit hash (never nil).
func (r *Runner) ListTags(ctx context.Context) ([]Tag, error) {
	out, err := r.RunString(ctx, "for-each-ref",
		"--format=%(refname:short)%00%(*objectname)%00%(objectname)%00%(subject)", "refs/tags")
	if err != nil {
		return nil, err
	}
	res := []Tag{}
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if line == "" {
			continue
		}
		f := strings.Split(line, "\x00")
		if len(f) < 4 {
			continue
		}
		h := f[1]
		if h == "" {
			h = f[2]
		}
		res = append(res, Tag{Name: f[0], Hash: h, Subject: f[3]})
	}
	return res, nil
}

// CreateTag creates an annotated tag when message is non-empty, else a lightweight one.
func (r *Runner) CreateTag(ctx context.Context, name, ref, message string) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("tag name is empty")
	}
	if _, err := r.Run(ctx, nil, "check-ref-format", "refs/tags/"+name); err != nil {
		return fmt.Errorf("invalid tag name %q", name)
	}
	args := []string{"tag"}
	if message != "" {
		args = append(args, "-a", "-m", message)
	}
	args = append(args, "--", name)
	if ref != "" {
		args = append(args, ref)
	}
	_, err := r.Run(ctx, nil, args...)
	return err
}

// DeleteTag deletes a local tag.
func (r *Runner) DeleteTag(ctx context.Context, name string) error {
	if name == "" {
		return errors.New("tag name is empty")
	}
	_, err := r.Run(ctx, nil, "tag", "-d", "--", name)
	return err
}
