package git

import (
	"context"
	"errors"
	"strconv"
	"strings"
)

// Signature returns the GPG verification of a commit (status N when unsigned).
func (r *Runner) Signature(ctx context.Context, hash string) (Signature, error) {
	if err := checkRev(hash); err != nil {
		return Signature{}, err
	}
	out, err := r.RunString(ctx, "show", "-s", "--no-color", "--no-show-signature", "--format=%G?%x00%GS%x00%GK%x00%GF%x00%GT%x00%GG", hash, "--")
	if err != nil {
		return Signature{}, err
	}
	f := strings.SplitN(out, "\x00", 6)
	for len(f) < 6 {
		f = append(f, "")
	}
	sig := Signature{
		Status: strings.TrimSpace(f[0]), Signer: f[1], Key: f[2], Fingerprint: f[3], Trust: f[4],
		Output: strings.TrimRight(f[5], "\r\n"),
	}
	// Without a usable gpg git reports N (and exits 0) even for a signed commit:
	// look for the signature header so it is not shown as "not signed".
	if sig.Status == "N" {
		if raw, err := r.RunString(ctx, "cat-file", "commit", hash); err == nil {
			head, _, _ := strings.Cut(raw, "\n\n")
			for _, l := range strings.Split(head, "\n") {
				if strings.HasPrefix(l, "gpgsig ") || strings.HasPrefix(l, "gpgsig-sha256 ") {
					sig.Status = "E"
					if sig.Output == "" {
						sig.Output = "The commit is signed, but git could not verify the signature (gpg is missing or failed)."
					}
					break
				}
			}
		}
	}
	return sig, nil
}

// Notes returns the note attached to a commit ("" when there is none).
func (r *Runner) Notes(ctx context.Context, hash string) (string, error) {
	if err := checkRev(hash); err != nil {
		return "", err
	}
	out, err := r.RunString(ctx, "notes", "show", hash)
	if err != nil {
		var ge *Error
		if errors.As(err, &ge) && strings.Contains(ge.Stderr, "no note found") {
			return "", nil
		}
		return "", err
	}
	return out, nil
}

// SetNote adds or replaces the note of a commit; the text goes to git on stdin.
func (r *Runner) SetNote(ctx context.Context, hash, text string) error {
	if err := checkRev(hash); err != nil {
		return err
	}
	if strings.TrimSpace(text) == "" {
		return errors.New("the note is empty; use Remove note")
	}
	_, err := r.Run(ctx, strings.NewReader(text), "notes", "add", "-f", "-F", "-", hash)
	return err
}

// RemoveNote deletes the note of a commit (no error when there is none).
func (r *Runner) RemoveNote(ctx context.Context, hash string) error {
	if err := checkRev(hash); err != nil {
		return err
	}
	_, err := r.Run(ctx, nil, "notes", "remove", "--ignore-missing", hash)
	return err
}

// ContainedIn lists the branches, remote branches and tags containing a commit
// and the nearest tag it derives from.
func (r *Runner) ContainedIn(ctx context.Context, hash string) (Containment, error) {
	c := Containment{Branches: []string{}, Remotes: []string{}, Tags: []string{}}
	if err := checkRev(hash); err != nil {
		return c, err
	}
	out, err := r.RunString(ctx, "for-each-ref", "--contains="+hash, "--format=%(refname)", "refs/heads", "refs/remotes", "refs/tags")
	if err != nil {
		return c, err
	}
	for _, ref := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(ref, "refs/heads/"):
			c.Branches = append(c.Branches, strings.TrimPrefix(ref, "refs/heads/"))
		case strings.HasPrefix(ref, "refs/remotes/"):
			if n := strings.TrimPrefix(ref, "refs/remotes/"); !strings.HasSuffix(n, "/HEAD") {
				c.Remotes = append(c.Remotes, n)
			}
		case strings.HasPrefix(ref, "refs/tags/"):
			c.Tags = append(c.Tags, strings.TrimPrefix(ref, "refs/tags/"))
		}
	}
	// describe fails when no tag is reachable: that just means "none".
	if d, err := r.RunString(ctx, "describe", "--tags", "--long", hash); err == nil {
		if i := strings.LastIndex(d, "-g"); i > 0 {
			rest := d[:i]
			if j := strings.LastIndex(rest, "-"); j > 0 {
				if n, err := strconv.Atoi(rest[j+1:]); err == nil {
					c.NearestTag, c.Distance = rest[:j], n
				}
			}
		}
	}
	return c, nil
}
