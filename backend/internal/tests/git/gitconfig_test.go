package gittests

import (
	. "consen-scribble/internal/git"

	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestGitConfigGlobal(t *testing.T) {
	globalPath := isolateGitConfig(t)
	ctx := context.Background()
	r := &Runner{Dir: t.TempDir()} // not a repository

	list, err := r.GitConfigList(ctx, "global")
	if err != nil || list == nil || len(list) != 0 {
		t.Fatalf("missing file list = %#v, %v; want [] nil", list, err)
	}
	if v, err := r.GitConfigGet(ctx, "global", "user.name"); err != nil || v.Set {
		t.Fatalf("Get on missing file = %+v, %v", v, err)
	}
	if err := r.GitConfigSet(ctx, "global", "user.name", "Nguyễn A"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(globalPath)
	if !strings.Contains(string(data), "Nguyễn A") {
		t.Fatalf("global file = %q", data)
	}
	if v, err := r.GitConfigGet(ctx, "global", "user.name"); err != nil || v != (ConfigValue{Value: "Nguyễn A", Set: true}) {
		t.Fatalf("Get = %+v, %v", v, err)
	}
	for i := 0; i < 2; i++ {
		if err := r.GitConfigUnset(ctx, "global", "user.name"); err != nil {
			t.Fatalf("unset #%d: %v", i, err)
		}
	}
	if err := r.GitConfigSet(ctx, "global", "Bad Key", "v"); err == nil || !strings.Contains(err.Error(), "does not contain a section") {
		t.Fatalf("Set bad key err = %v", err)
	}
	if _, err := r.GitConfigGet(ctx, "global", "Bad Key"); err == nil || !strings.Contains(err.Error(), "does not contain a section") {
		t.Fatalf("Get bad key err = %v", err)
	}
	if err := r.GitConfigSet(ctx, "global", "", "v"); err == nil {
		t.Fatal("empty key must fail")
	}
	if err := r.GitConfigSet(ctx, "global", "-x.y", "-v"); err != nil {
		t.Fatal(err)
	}
	if v, err := r.GitConfigGet(ctx, "global", "-x.y"); err != nil || v != (ConfigValue{Value: "-v", Set: true}) {
		t.Fatalf("dash key/value Get = %+v, %v", v, err)
	}
	if err := r.GitConfigUnset(ctx, "global", "-x.y"); err != nil {
		t.Fatal(err)
	}
	if v, _ := r.GitConfigGet(ctx, "global", "-x.y"); v.Set {
		t.Fatal("dash key still set after unset")
	}
}

func TestGitConfigMultiValueAndList(t *testing.T) {
	isolateGitConfig(t)
	ctx := context.Background()
	r := newTestRepo(t)
	mustGit(t, r, "config", "--add", "--", "a.b", "1")
	mustGit(t, r, "config", "--add", "--", "a.b", "2")
	if v, err := r.GitConfigGet(ctx, "local", "a.b"); err != nil || v != (ConfigValue{Value: "2", Set: true}) {
		t.Fatalf("Get multi = %+v, %v", v, err)
	}
	mustGit(t, r, "config", "--", "x.y", "l1\nl2")
	f, err := os.OpenFile(filepath.Join(r.Dir, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("[v]\n\tflag\n")
	f.Close()

	list, err := r.GitConfigList(ctx, "local")
	if err != nil {
		t.Fatal(err)
	}
	var ab []string
	has := map[string]bool{}
	for _, e := range list {
		if e.Key == "a.b" {
			ab = append(ab, e.Value)
		}
		has[e.Key+"="+e.Value] = true
	}
	if !reflect.DeepEqual(ab, []string{"1", "2"}) {
		t.Fatalf("a.b entries = %v", ab)
	}
	if !has["x.y=l1\nl2"] {
		t.Fatalf("multi-line value missing: %+v", list)
	}
	if !has["v.flag="] {
		t.Fatalf("valueless key missing: %+v", list)
	}
	if err := r.GitConfigSet(ctx, "local", "a.c", "l1\nl2\n"); err != nil {
		t.Fatal(err)
	}
	if v, err := r.GitConfigGet(ctx, "local", "a.c"); err != nil || v.Value != "l1\nl2\n" {
		t.Fatalf("trailing newline lost: %+v, %v", v, err)
	}
	if err := r.GitConfigUnset(ctx, "local", "a.c"); err != nil {
		t.Fatal(err)
	}
	if err := r.GitConfigSet(ctx, "local", "a.b", "3"); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, r, "config", "--get-all", "a.b"); got != "3" {
		t.Fatalf("after Set a.b = %q", got)
	}
	mustGit(t, r, "config", "--add", "--", "a.b", "4")
	if err := r.GitConfigUnset(ctx, "local", "a.b"); err != nil {
		t.Fatal(err)
	}
	if v, err := r.GitConfigGet(ctx, "local", "a.b"); err != nil || v.Set {
		t.Fatalf("multi-valued key after Unset = %+v, %v", v, err)
	}
}

func TestGitConfigScopes(t *testing.T) {
	isolateGitConfig(t)
	ctx := context.Background()
	r := newTestRepo(t)
	_, err := r.GitConfigGet(ctx, "bogus", "a.b")
	if err == nil || !strings.Contains(err.Error(), `invalid config scope "bogus"`) {
		t.Fatalf("Get bogus err = %v", err)
	}
	err = r.GitConfigSet(ctx, "", "a.b", "x")
	if err == nil || !strings.Contains(err.Error(), `invalid config scope ""`) {
		t.Fatalf("Set empty scope err = %v", err)
	}
	if v, err := r.GitConfigGet(ctx, "", "user.name"); err != nil || v.Value != "Test User" || !v.Set {
		t.Fatalf("effective Get = %+v, %v", v, err)
	}
}

func TestGitConfigSystem(t *testing.T) {
	isolateGitConfig(t)
	path := isolateSystemConfig(t)
	ctx := context.Background()
	r := &Runner{Dir: t.TempDir()}
	if err := r.GitConfigSet(ctx, "system", "a.b", "c"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "b = c") {
		t.Fatalf("system file = %q", data)
	}
	list, err := r.GitConfigList(ctx, "system")
	if err != nil || !reflect.DeepEqual(list, []ConfigEntry{{Key: "a.b", Value: "c"}}) {
		t.Fatalf("system list = %+v, %v", list, err)
	}
}

func TestGitConfigWithoutRepo(t *testing.T) {
	isolateGitConfig(t)
	ctx := context.Background()
	outer := newTestRepo(t)
	mustGit(t, outer, "config", "user.name", "Outer")
	t.Chdir(outer.Dir)
	// control: an empty Dir reads the current directory's repository
	if v, err := (&Runner{}).GitConfigGet(ctx, "", "user.name"); err != nil || v.Value != "Outer" {
		t.Fatalf("control Get = %+v, %v; want Outer", v, err)
	}
	// the neutral dir does not
	if v, err := (&Runner{Dir: os.TempDir()}).GitConfigGet(ctx, "", "user.name"); err != nil || v.Set {
		t.Fatalf("neutral Get = %+v, %v; want unset", v, err)
	}
	if _, err := (&Runner{Dir: t.TempDir()}).GitConfigList(ctx, "local"); err == nil {
		t.Fatal("local list outside a repository must fail")
	}
}
