package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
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
	args, err := TagArgs(o)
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

// TagArgs builds the `git tag` arguments for o, validating it.
func TagArgs(o TagOptions) ([]string, error) {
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

// PushTag pushes one tag (refs/tags/<name>). Empty remote means the upstream
// remote of the current branch, else "origin", else the only configured remote.
func (r *Runner) PushTag(ctx context.Context, remote, name string, onLine func(string)) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("tag name is empty") // an empty TagName would push the branch
	}
	return r.Push(ctx, PushOptions{Remote: remote, TagName: name}, onLine)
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

// VerifyTag runs `git tag -v`. Exit code 1 (unsigned, bad or unknown tag) is a
// result, not an error: Valid=false with git's output.
func (r *Runner) VerifyTag(ctx context.Context, name string) (TagVerification, error) {
	if strings.TrimSpace(name) == "" {
		return TagVerification{}, errors.New("tag name is empty")
	}
	cmd, ent, err := r.command(ctx, []string{"tag", "-v", "--", name})
	if err != nil {
		return TagVerification{}, err
	}
	defer ent.release()
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err = startCmd(cmd, ent); err != nil {
		return TagVerification{}, cancelled(ctx, err)
	}
	err = cmd.Wait()
	if err != nil && ent.wasKilled() {
		return TagVerification{}, ErrCancelled
	}
	text := strings.TrimSpace(out.String())
	if err == nil {
		return TagVerification{Valid: true, Output: text}, nil
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 1 {
		return TagVerification{Valid: false, Output: text}, nil
	}
	if text != "" {
		return TagVerification{}, fmt.Errorf("git tag -v: %s", text)
	}
	return TagVerification{}, err
}
