package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func repo(t *testing.T) (dir string, first, second string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	git := func(args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return string(bytes.TrimSpace(out))
	}
	git("init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o644)
	git("add", ".")
	git("commit", "-qm", "one")
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\ntwo\n"), 0o644)
	git("commit", "-qam", "two")
	git("commit", "-q", "--allow-empty", "-m", "empty")
	return dir, git("rev-parse", "HEAD~1"), git("rev-parse", "HEAD")
}

func runCLI(args ...string) (int, []byte) {
	var out, errs bytes.Buffer
	code := run(args, &out, &errs)
	return code, out.Bytes()
}

func TestFingerprintThenCheck(t *testing.T) {
	dir, fix, _ := repo(t)
	code, out := runCLI("fingerprint", "--repo", dir, fix)
	if code != 0 {
		t.Fatalf("fingerprint exit %d: %s", code, out)
	}
	file := filepath.Join(t.TempDir(), "fp.json")
	os.WriteFile(file, out, 0o644)
	code, out = runCLI("check", "--repo", dir, "--fingerprint", file, "--target", "HEAD")
	var res map[string]any
	if code != 0 || json.Unmarshal(out, &res) != nil {
		t.Fatalf("check exit %d: %s", code, out)
	}
	if res["history"] != "verified" || res["patch"] != "original found" || res["revert"] != "none detected in analysed history" {
		t.Fatalf("unexpected result: %s", out)
	}
}

func TestExitStatuses(t *testing.T) {
	dir, fix, empty := repo(t)
	cases := []struct {
		name string
		args []string
		want int
	}{
		{"refused fingerprint", []string{"fingerprint", "--repo", dir, empty}, 1},
		{"no command", nil, 2},
		{"unknown command", []string{"deploy"}, 2},
		{"no commit", []string{"fingerprint", "--repo", dir}, 2},
		{"check without target", []string{"check", "--repo", dir, "--commits", fix}, 2},
		{"check with both sources", []string{"check", "--repo", dir, "--target", "HEAD", "--commits", fix, "--fingerprint", "x"}, 2},
		{"unreadable fingerprint", []string{"check", "--repo", dir, "--target", "HEAD", "--fingerprint", filepath.Join(dir, "missing.json")}, 2},
		{"impossible result is still computed", []string{"check", "--repo", dir, "--target", "0000000000000000000000000000000000000000", "--commits", fix}, 0},
		{"no fingerprint stored", []string{"check", "--repo", dir, "--target", "HEAD", "--commits", fix}, 0},
	}
	for _, c := range cases {
		if code, out := runCLI(c.args...); code != c.want {
			t.Errorf("%s: exit %d, want %d (%s)", c.name, code, c.want, out)
		}
	}
	_, out := runCLI("fingerprint", "--repo", dir, empty)
	var refusal struct {
		Error struct{ Reason, Commit string }
	}
	if json.Unmarshal(out, &refusal) != nil || refusal.Error.Reason != "empty change" || refusal.Error.Commit != empty {
		t.Errorf("refusal not reported as JSON with its reason and commit: %s", out)
	}
}
