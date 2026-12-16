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

// CreateTag creates a tag of the given kind. Annotated and signed tags need
// a message: without -m git would ask for one in an editor, which is disabled.
// The ref is checked first so that a typo does not leave a half-made tag.
func (r *Runner) CreateTag(ctx context.Context, o TagOptions) error {
	args, err := tagArgs(o)
	if err != nil {
		return err
	}
	if _, err := r.Run(ctx, nil, "check-ref-format", "refs/tags/"+o.Name); err != nil {
		return fmt.Errorf("invalid tag name %q", o.Name)
	}
	if o.Ref != "" {
		if _, err := r.Run(ctx, nil, "rev-parse", "--verify", "--quiet", "--end-of-options", o.Ref+"^{commit}"); err != nil {
			return fmt.Errorf("unknown revision %q", o.Ref)
		}
	}
	_, err = r.Run(ctx, nil, args...)
	return err
}

// tagArgs builds the `git tag` arguments for o, validating it.
func tagArgs(o TagOptions) ([]string, error) {
	if strings.TrimSpace(o.Name) == "" {
		return nil, errors.New("tag name is empty")
	}
	args := []string{"tag"}
	switch o.Kind {
	case TagLightweight, "":
	case TagAnnotated:
		args = append(args, "-a")
	case TagSigned:
		args = append(args, "-s")
	case TagSignedKey:
		key := strings.TrimSpace(o.KeyID)
		if key == "" {
			return nil, errors.New("GPG key id is empty")
		}
		args = append(args, "-u", key)
	default:
		return nil, fmt.Errorf("unknown tag kind %q", o.Kind)
	}
	if o.Kind != TagLightweight && o.Kind != "" {
		if strings.TrimSpace(o.Message) == "" {
			return nil, errors.New("tag message is empty")
		}
		args = append(args, "-m", o.Message)
	}
	args = append(args, "--", o.Name)
	if o.Ref != "" {
		args = append(args, o.Ref)
	}
	return args, nil
}

// PushTag pushes one tag with `git push --progress <remote> refs/tags/<name>`.
// Empty remote means the upstream remote of the current branch, else "origin".
func (r *Runner) PushTag(ctx context.Context, remote, name string, onLine func(string)) error {
	if err := ctx.Err(); err != nil {
		return ErrCancelled
	}
	if strings.TrimSpace(name) == "" {
		return errors.New("tag name is empty")
	}
	if remote == "" {
		remote = r.defaultRemote(ctx)
	}
	return cancelled(ctx, r.RunStream(ctx, onLine, "push", "--progress", remote, "refs/tags/"+name))
}

// DeleteRemoteTag deletes a tag on remote with
// `git push --progress <remote> :refs/tags/<name>` ("" = the default remote).
func (r *Runner) DeleteRemoteTag(ctx context.Context, remote, name string, onLine func(string)) error {
	if err := ctx.Err(); err != nil {
		return ErrCancelled
	}
	if strings.TrimSpace(name) == "" {
		return errors.New("tag name is empty")
	}
	if remote == "" {
		remote = r.defaultRemote(ctx)
	}
	return cancelled(ctx, r.RunStream(ctx, onLine, "push", "--progress", remote, ":refs/tags/"+name))
}

// DeleteTag deletes a local tag.
func (r *Runner) DeleteTag(ctx context.Context, name string) error {
	if name == "" {
		return errors.New("tag name is empty")
	}
	_, err := r.Run(ctx, nil, "tag", "-d", "--", name)
	return err
}
