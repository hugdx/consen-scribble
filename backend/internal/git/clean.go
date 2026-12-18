package git

import (
	"context"
	"errors"
	"strings"
)

const cleanChunk = 100

func cleanArgs(mode string, opts CleanOptions, paths []string) ([]string, error) {
	if opts.IgnoredToo && opts.OnlyIgnored {
		return nil, errors.New("choose either ignored files too or only ignored files")
	}
	args := []string{"--literal-pathspecs", "clean", mode}
	if opts.Directories {
		args = append(args, "-d")
	}
	if opts.IgnoredToo {
		args = append(args, "-x")
	}
	if opts.OnlyIgnored {
		args = append(args, "-X")
	}
	args = append(args, "--")
	return append(args, paths...), nil
}

// CleanPreview lists what Clean would delete (git clean -n) without deleting.
func (r *Runner) CleanPreview(ctx context.Context, opts CleanOptions) ([]string, error) {
	args, err := cleanArgs("-n", opts, opts.Paths)
	if err != nil {
		return nil, err
	}
	out, err := r.Run(ctx, nil, args...)
	if err != nil {
		return nil, err
	}
	res := []string{}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimRight(line, "\r")
		if rest, ok := strings.CutPrefix(line, "Would remove "); ok {
			res = append(res, unquote(rest))
		}
	}
	return res, nil
}

// Clean deletes exactly opts.Paths (git clean -f). Nested repositories are
// never removed because -ff is never used.
func (r *Runner) Clean(ctx context.Context, opts CleanOptions) error {
	if opts.IgnoredToo && opts.OnlyIgnored {
		return errors.New("choose either ignored files too or only ignored files")
	}
	if len(opts.Paths) == 0 {
		return errors.New("nothing to clean")
	}
	for _, p := range opts.Paths {
		if p == "" {
			return errors.New("empty path in clean list")
		}
	}
	for i := 0; i < len(opts.Paths); i += cleanChunk {
		end := min(i+cleanChunk, len(opts.Paths))
		args, err := cleanArgs("-f", opts, opts.Paths[i:end])
		if err != nil {
			return err
		}
		if _, err := r.Run(ctx, nil, args...); err != nil {
			return err
		}
	}
	return nil
}
