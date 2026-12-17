package git

import (
	"context"
	"os"
)

// Init creates dir if needed and runs `git init [--bare]` in it. r.Dir may be empty.
func (r *Runner) Init(ctx context.Context, dir string, bare bool) error {
	if err := requireNonEmpty("directory", dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	args := []string{"init"}
	if bare {
		args = append(args, "--bare")
	}
	args = append(args, "--", dir)
	_, err := r.Run(ctx, nil, args...)
	return err
}
