package git

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ConfigEntry is one key/value pair of `git config --list`.
type ConfigEntry struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// ConfigValue is the result of GitConfigGet.
type ConfigValue struct {
	Value string `json:"value"`
	Set   bool   `json:"set"`
}

// configScopeFlag maps a scope to its git flag. "" (the effective value across
// all scopes) is allowed only when allowEffective is true.
func configScopeFlag(scope string, allowEffective bool) ([]string, error) {
	switch scope {
	case "global", "local", "system":
		return []string{"--" + scope}, nil
	case "":
		if allowEffective {
			return nil, nil
		}
	}
	return nil, fmt.Errorf("invalid config scope %q", scope)
}

func checkConfigKey(key string) error {
	if strings.TrimSpace(key) == "" {
		return errors.New("config key is empty")
	}
	if strings.HasPrefix(key, "-") {
		return fmt.Errorf("invalid config key %q", RedactURL(key))
	}
	return nil
}

// isMissingConfigFile reports git's "unable to read config file" failure for a
// global or system file that does not exist.
func isMissingConfigFile(err error) bool {
	var ge *Error
	return errors.As(err, &ge) && ge.ExitCode == 128 && strings.Contains(ge.Stderr, "No such file or directory")
}

// GitConfigGet reads a key. scope "" is the effective value (git's precedence);
// a multi-valued key returns its last value. A key that is not set (also a
// missing global or system file) gives Set == false; an invalid key is an error.
func (r *Runner) GitConfigGet(ctx context.Context, scope, key string) (ConfigValue, error) {
	flag, err := configScopeFlag(scope, true)
	if err != nil {
		return ConfigValue{}, err
	}
	if err := checkConfigKey(key); err != nil {
		return ConfigValue{}, err
	}
	args := append([]string{"config"}, flag...)
	args = append(args, "--get", "--", key)
	out, err := r.Run(ctx, nil, args...)
	if err != nil {
		var ge *Error
		if errors.As(err, &ge) && ge.ExitCode == 1 && strings.TrimSpace(ge.Stderr) == "" {
			return ConfigValue{}, nil
		}
		if isMissingConfigFile(err) {
			return ConfigValue{}, nil
		}
		return ConfigValue{}, err
	}
	return ConfigValue{Value: strings.TrimRight(string(out), "\r\n"), Set: true}, nil
}

// GitConfigSet replaces every value of key in scope (global, local or system).
func (r *Runner) GitConfigSet(ctx context.Context, scope, key, value string) error {
	flag, err := configScopeFlag(scope, false)
	if err != nil {
		return err
	}
	if err := checkConfigKey(key); err != nil {
		return err
	}
	args := append([]string{"config"}, flag...)
	args = append(args, "--replace-all", "--", key, value)
	_, err = r.Run(ctx, nil, args...)
	return err
}

// GitConfigUnset removes every value of key in scope; an unset key is not an error.
func (r *Runner) GitConfigUnset(ctx context.Context, scope, key string) error {
	flag, err := configScopeFlag(scope, false)
	if err != nil {
		return err
	}
	if err := checkConfigKey(key); err != nil {
		return err
	}
	args := append([]string{"config"}, flag...)
	args = append(args, "--unset-all", "--", key)
	_, err = r.Run(ctx, nil, args...)
	var ge *Error
	if errors.As(err, &ge) && ge.ExitCode == 5 {
		return nil
	}
	if isMissingConfigFile(err) {
		return nil
	}
	return err
}

// GitConfigList lists the entries of scope ("" = all scopes) in file order.
// The result is never nil; a missing global or system file is an empty list.
func (r *Runner) GitConfigList(ctx context.Context, scope string) ([]ConfigEntry, error) {
	flag, err := configScopeFlag(scope, true)
	if err != nil {
		return nil, err
	}
	args := append([]string{"config"}, flag...)
	args = append(args, "-z", "--list")
	out, err := r.Run(ctx, nil, args...)
	if err != nil {
		if isMissingConfigFile(err) {
			return []ConfigEntry{}, nil
		}
		return nil, err
	}
	return parseConfigList(string(out)), nil
}

// parseConfigList parses `-z --list`: entries end in NUL, key and value are
// separated by the first newline; no newline means a valueless key.
func parseConfigList(s string) []ConfigEntry {
	entries := []ConfigEntry{}
	for _, rec := range strings.Split(s, "\x00") {
		if rec == "" {
			continue
		}
		key, value, _ := strings.Cut(rec, "\n")
		entries = append(entries, ConfigEntry{Key: key, Value: value})
	}
	return entries
}
