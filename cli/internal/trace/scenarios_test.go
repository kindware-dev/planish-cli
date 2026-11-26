package trace

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kindware-dev/planish-cli/cli/internal/contract"
)

// lab builds the repositories of the contract's scenario table with its own git commands and records
// what Compute and Check return; the test then compares every record with that table.
type lab struct {
	t       *testing.T
	w       string
	dir     string
	fp      *Fingerprint
	commits []string
	target  string
	got     map[string]string
	order   []string
}

func (l *lab) env(extra ...string) []string {
	return append(append(os.Environ(),
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CEILING_DIRECTORIES="+l.w,
		"GIT_AUTHOR_NAME=lab", "GIT_AUTHOR_EMAIL=lab@planish.test",
		"GIT_COMMITTER_NAME=lab", "GIT_COMMITTER_EMAIL=lab@planish.test",
		"GIT_AUTHOR_DATE=2026-01-01T00:00:00Z", "GIT_COMMITTER_DATE=2026-01-01T00:00:00Z",
		"GIT_EDITOR=true", "GIT_MERGE_AUTOEDIT=no"), extra...)
}

func (l *lab) exec(extra []string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Env = l.dir, l.env(extra...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out)), nil
}

func (l *lab) git(args ...string) string {
	l.t.Helper()
	out, err := l.exec(nil, args...)
	if err != nil {
		l.t.Fatal(err)
	}
	return out
}

func (l *lab) gitAt(date string, args ...string) {
	l.t.Helper()
	if _, err := l.exec([]string{"GIT_COMMITTER_DATE=" + date}, args...); err != nil {
		l.t.Fatal(err)
	}
}

func (l *lab) try(args ...string) { l.exec(nil, args...) }

func (l *lab) cd(path string) {
	if !filepath.IsAbs(path) {
		path = filepath.Join(l.w, path)
	}
	l.dir = path
}

func (l *lab) sh(name string, args ...string) {
	l.t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = l.dir
	if out, err := cmd.CombinedOutput(); err != nil {
		l.t.Fatalf("%s %v: %v: %s", name, args, err, out)
	}
}

func (l *lab) read(file string) []string {
	l.t.Helper()
	data, err := os.ReadFile(filepath.Join(l.dir, file))
	if err != nil {
		l.t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

func (l *lab) write(file, content string) {
	l.t.Helper()
	if err := os.WriteFile(filepath.Join(l.dir, file), []byte(content), 0o644); err != nil {
		l.t.Fatal(err)
	}
}

// edit replaces every line equal to old with new (new may hold several lines); at is the only
// line number to touch, or 0 for all.
func (l *lab) editAt(at int, file, old, new string) {
	l.t.Helper()
	lines, hit := l.read(file), false
	for i, line := range lines {
		if line == old && (at == 0 || at == i+1) {
			lines[i], hit = new, true
		}
	}
	if !hit {
		l.t.Fatalf("%s: no line %q", file, old)
	}
	l.write(file, strings.Join(lines, "\n")+"\n")
}

func (l *lab) edit(file, old, new string) { l.editAt(0, file, old, new) }

func (l *lab) rev(r string) string { return l.git("rev-parse", r) }

func (l *lab) fingerprint(revs ...string) {
	l.t.Helper()
	fp, err := Compute(l.dir, revs)
	if err != nil {
		l.t.Fatalf("fingerprint %v: %v", revs, err)
	}
	l.fp, l.commits = fp, nil
}

func (l *lab) record(id, value string) {
	if _, ok := l.got[id]; ok {
		l.t.Fatalf("scenario %s recorded twice", id)
	}
	l.got[id] = value
	l.order = append(l.order, id)
}

func (l *lab) row(id string) {
	r := Check(l.dir, l.fp, l.commits, l.target)
	l.record(id, r.History+" | "+r.Patch+" | "+r.Revert)
}

func (l *lab) fpRow(id string, revs ...string) {
	_, err := Compute(l.dir, revs)
	var r *Refusal
	switch {
	case err == nil:
		l.record(id, "fingerprint computed")
	case errors.As(err, &r):
		l.record(id, "fingerprint fails: "+r.Reason)
	default:
		l.record(id, "fingerprint fails: "+err.Error())
	}
}

func TestContractScenarios(t *testing.T) {
	if testing.Short() {
		t.Skip("builds about eighty repositories")
	}
	w, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", w)
	l := &lab{t: t, w: w, target: "HEAD", got: map[string]string{}}
	build(l)

	rows, err := contract.Table("## 7.", "#", "Scenario", "History", "Patch", "Revert")
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, r := range rows {
		id := r[0]
		if id == "14" || id == "15" {
			continue
		}
		want = append(want, id)
		expected := r[2]
		if r[3] != "" || r[4] != "" {
			revert := r[4]
			if revert == "none detected" {
				revert = NoneDetected
			}
			expected = r[2] + " | " + r[3] + " | " + revert
		}
		got, ok := l.got[id]
		switch {
		case !ok:
			t.Errorf("scenario %s: in the contract, not built by this test", id)
		case got != expected:
			t.Errorf("scenario %s:\n got  %s\n want %s", id, got, expected)
		}
	}
	if strings.Join(want, ",") != strings.Join(l.order, ",") {
		t.Errorf("scenario order differs from the contract's table:\n test     %v\n contract %v", l.order, want)
	}
}

const golden = "754055c8b75ef24963fc7dfdc9e8211cceb24641"

func build(l *lab) {
	l.dir = l.w
	l.git("init", "-q", "-b", "main", "origin")
	l.cd("origin")
	var app strings.Builder
	for i := 1; i <= 80; i++ {
		fmt.Fprintf(&app, "line %d\n", i)
	}
	l.write("app.js", app.String())
	l.git("add", ".")
	l.git("commit", "-qm", "base")
	base := l.rev("HEAD")
	l.git("switch", "-qc", "fix")
	l.edit("app.js", "line 10", "line 10 fixed")
	l.git("commit", "-qam", "fix one")
	l.edit("app.js", "line 20", "line 20 fixed")
	l.git("commit", "-qam", "fix two")
	f1, f2 := l.rev("HEAD~1"), l.rev("HEAD")
	l.git("switch", "-qc", "fix3", base)
	l.edit("app.js", "line 30", "line 30 fixed")
	l.git("commit", "-qam", "fix part one")
	l.edit("app.js", "line 70", "line 70 unrelated")
	l.git("commit", "-qam", "unrelated work in between")
	l.edit("app.js", "line 40", "line 40 fixed")
	l.git("commit", "-qam", "fix part two")
	g1, g3 := l.rev("HEAD~2"), l.rev("HEAD")
	l.git("switch", "-q", "main")
	l.edit("app.js", "line 60", "line 60 other")
	l.git("commit", "-qam", "other work, same file")
	m := l.rev("HEAD")

	l.git("switch", "-qc", "gold", m)
	l.edit("app.js", "line 3", "line 3 golden")
	l.write("b.txt", "golden\n")
	l.git("add", "b.txt")
	l.git("commit", "-qam", "two files")
	l.fingerprint("gold")
	l.record("0", "patch-id `"+l.fp.Commits[0].PatchID+"`")
	l.git("switch", "-q", "main")

	l.fingerprint(f1, f2)
	l.git("switch", "-qc", "s1", m)
	l.edit("app.js", "line 10", "line 10 fixed")
	l.edit("app.js", "line 20", "line 20 fixed")
	l.git("commit", "-qam", "direct")
	l.row("1")
	l.git("switch", "-qc", "s2", m)
	l.git("merge", "-q", "--no-ff", "fix", "-m", "merge")
	l.row("2")
	l.git("switch", "-qc", "s3", m)
	l.git("merge", "-q", "--squash", "fix")
	l.git("commit", "-qm", "squash")
	l.row("3")
	l.git("switch", "-qc", "s4", "fix")
	l.git("rebase", "-q", m)
	l.row("4")
	l.git("switch", "-qc", "s5", m)
	l.git("cherry-pick", f1, f2)
	l.row("5")
	l.git("switch", "-qc", "s6", m)
	l.git("cherry-pick", f1)
	l.row("6")
	l.git("switch", "-qc", "s7", "s2")
	l.git("revert", "--no-edit", "-m", "1", "HEAD")
	s7 := l.rev("HEAD")
	l.row("7")
	l.git("switch", "-qc", "s8", "s5")
	l.git("revert", "--no-edit", "HEAD")
	l.row("8")
	l.git("switch", "-qc", "s9", m)
	l.edit("app.js", "line 10", "line 10 repaired another way")
	l.edit("app.js", "line 20", "line 20 repaired another way")
	l.git("commit", "-qam", "rewrite")
	l.row("9")
	l.git("switch", "-qc", "s10", "s2")
	l.edit("app.js", "line 10 fixed", "line 10 fixed (refactored)")
	l.git("commit", "-qam", "refactor")
	l.row("10")
	l.git("switch", "-qc", "s10b", "s2")
	l.edit("app.js", "line 10 fixed", "line 10")
	l.git("commit", "-qam", "manual undo")
	l.row("10b")
	l.git("switch", "-qc", "s10c", "s2")
	l.edit("app.js", "line 10 fixed", "line 10 undone differently")
	l.git("commit", "-qam", "manual undo, other text")
	l.row("10c")
	l.git("switch", "-qc", "s11", m)
	l.edit("app.js", "line 20", "line 20 changed by someone else")
	l.git("commit", "-qam", "concurrent")
	l.try("merge", "-q", "--squash", "fix")
	var kept []string
	for _, line := range l.read("app.js") {
		if strings.HasPrefix(line, "<<<<<<< ") || line == "=======" || strings.HasPrefix(line, ">>>>>>> ") ||
			line == "line 20 changed by someone else" {
			continue
		}
		kept = append(kept, line)
	}
	l.write("app.js", strings.Join(kept, "\n")+"\n")
	l.git("add", "app.js")
	l.git("commit", "-qm", "squash, conflict resolved")
	l.row("11")
	l.git("switch", "-qc", "s13", m)
	l.git("mv", "app.js", "main.js")
	l.git("commit", "-qm", "rename")
	l.try("merge", "-q", "--squash", "fix")
	l.try("commit", "-qm", "squash after rename")
	l.row("13")
	l.git("switch", "-qc", "s16", s7)
	l.git("revert", "--no-edit", "HEAD")
	l.row("16")
	l.git("switch", "-qc", "s17", s7)
	l.git("cherry-pick", f1, f2)
	l.row("17")
	l.git("switch", "-qc", "s18x", m)
	l.git("cherry-pick", f1, f2)
	l.git("switch", "-qc", "s18", s7)
	l.git("merge", "-q", "--no-edit", "s18x")
	l.row("18")
	l.git("switch", "-qc", "s18b", s7)
	l.git("merge", "-q", "--no-edit", "-s", "ours", "s18x")
	l.row("18b")
	l.git("switch", "-qc", "s18c", s7)
	l.git("merge", "-q", "--no-ff", "--no-edit", "-s", "ours", "s17")
	l.row("18c")

	l.fingerprint(g1, g3)
	l.git("switch", "-qc", "s19a", m)
	l.git("cherry-pick", g1, g3)
	l.row("19a")
	l.git("switch", "-qc", "s19b", m)
	l.git("merge", "-q", "--squash", "fix3")
	l.git("commit", "-qm", "squash with the unrelated commit")
	l.row("19b")
	l.git("switch", "-qc", "s19c", m)
	l.git("merge", "-q", "--no-ff", "fix3", "-m", "merge3")
	merge3 := l.rev("HEAD")
	l.row("19c")
	l.fingerprint(merge3)
	l.row("19d")
	l.git("switch", "-qc", "e-a", base)
	l.edit("app.js", "line 50", "line 50 fixed")
	l.git("commit", "-qam", "fix on branch a")
	ea := l.rev("HEAD")
	l.git("switch", "-qc", "e-b", base)
	l.edit("app.js", "line 54", "line 54 other")
	l.git("commit", "-qam", "other work on branch b")
	l.edit("app.js", "line 58", "line 58 fixed")
	l.git("commit", "-qam", "fix on branch b")
	eb2 := l.rev("HEAD")
	l.fingerprint(ea, eb2)
	l.git("switch", "-qc", "s19e", m)
	l.git("merge", "-q", "--squash", "e-b")
	l.git("commit", "-qm", "squash of branch b")
	l.row("19e")

	l.fingerprint(f1)
	l.git("switch", "-qc", "s23", m)
	l.edit("app.js", "line 10", "line 10 fixed")
	l.edit("app.js", "line 5", "line 5 other")
	l.git("commit", "-qam", "same line 10, mixed with other work")
	l.edit("app.js", "line 10 fixed", "line 10")
	l.git("commit", "-qam", "line 10 back")
	l.row("23")
	l.git("cherry-pick", f1)
	l.row("23b")
	l.git("switch", "-qc", "s23x", m)
	l.git("cherry-pick", f1)
	l.git("switch", "-q", "s23")
	l.git("switch", "-qc", "s23c", "HEAD~1")
	l.git("merge", "-q", "--no-edit", "s23x")
	l.row("23c")

	l.git("tag", "-a", "-m", "annotated", "tagF2", f2)
	l.fingerprint(f1, f2, f1, "fix", "tagF2")
	l.git("switch", "-q", "s3")
	l.row("24")
	l.fingerprint(base)
	l.git("switch", "-q", "s2")
	l.row("21")
	l.fingerprint(base, f1)
	l.git("switch", "-q", "s5")
	l.row("21b")

	l.fingerprint(f1, f2)
	l.cd(l.w)
	l.sh("cp", "-R", "origin", "corrupt")
	l.cd("corrupt")
	l.git("switch", "-q", "s2")
	removeObject(l, m)
	l.row("20")
	s5a := l.rev("s5~1")
	l.fpRow("22", s5a)
	l.fpRow("22b", m)
	l.fp, l.commits = nil, []string{s5a}
	l.cd("origin")
	l.git("switch", "-q", "s5")
	l.row("22c")
	l.cd(l.w)
	l.sh("cp", "-R", "origin", "noblob")
	l.cd("noblob")
	removeObject(l, l.rev(s5a+":app.js"))
	l.fpRow("22d", s5a)

	l.cd("origin")
	l.fingerprint(f1, f2)
	l.cd(l.w)
	l.sh("cp", "-R", "origin", "broken")
	l.cd("broken")
	l.git("switch", "-q", "s2")
	l.write(".git/HEAD", "garbage\n")
	l.row("25")
	l.cd(l.w)
	l.git("init", "-q", "nest")
	l.sh("cp", "-R", "origin", "nest/inner")
	l.cd("nest/inner")
	l.git("switch", "-q", "s2")
	l.write(".git/HEAD", "garbage\n")
	l.row("25b")
	l.cd("origin")
	l.git("worktree", "add", "-q", "--detach", filepath.Join(l.w, "wt"), "s2")
	l.cd("wt")
	l.row("25c")
	l.cd(l.w)
	l.git("clone", "-q", "--bare", "file://"+l.w+"/origin", "bare.git")
	l.cd("bare.git")
	l.target = "s2"
	l.row("25d")
	l.target = "HEAD"

	l.cd(l.w)
	l.git("clone", "-q", "--depth", "1", "--branch", "s2", "file://"+l.w+"/origin", "shallow")
	l.cd("shallow")
	l.row("12")
	l.cd(l.w)
	l.sh("cp", "-R", "origin", "gone")
	l.git("clone", "-q", "--depth", "1", "--branch", "s2", "file://"+l.w+"/gone", "shallow2")
	os.RemoveAll(filepath.Join(l.w, "gone"))
	l.cd("shallow2")
	l.row("12b")
	l.cd("origin")
	s5tip := l.rev("s5")
	l.fingerprint(s5tip)
	ref := l.fp.Commits[0].PatchID
	l.cd(l.w)
	l.git("clone", "-q", "--depth", "1", "--branch", "s5", "file://"+l.w+"/origin", "fpshallow")
	l.cd("fpshallow")
	if fp, err := Compute(l.dir, []string{s5tip}); err != nil {
		l.record("12c", "fingerprint fails: "+err.Error())
	} else if fp.Commits[0].PatchID != ref {
		l.record("12c", "fingerprint computed, another id")
	} else {
		l.record("12c", "fingerprint computed, same ids as a full clone")
	}
	l.cd(l.w)
	l.sh("cp", "-R", "origin", "gone2")
	l.git("clone", "-q", "--depth", "1", "--branch", "s5", "file://"+l.w+"/gone2", "fpshallow2")
	os.RemoveAll(filepath.Join(l.w, "gone2"))
	l.cd("fpshallow2")
	l.fpRow("12d", s5tip)

	l.cd(l.w)
	l.sh("cp", "-R", "origin", "hostile")
	l.cd("hostile")
	for _, kv := range []string{"color.ui=always", "diff.noprefix=true", "diff.algorithm=histogram",
		"diff.interHunkContext=5", "core.abbrev=12", "diff.renames=false", "log.showRoot=false",
		"core.quotePath=false", "diff.relative=true", "diff.external=/usr/bin/true",
		"log.showSignature=true", "diff.indentHeuristic=false"} {
		k, v, _ := strings.Cut(kv, "=")
		l.git("config", k, v)
	}
	l.write(".git/info/attributes", "*.js binary\n")
	l.write(".gitattributes", "*.js -diff\n")
	os.Setenv("GIT_EXTERNAL_DIFF", "/usr/bin/true")
	l.fingerprint(f1, f2)
	l.cd("origin")
	l.git("switch", "-q", "s7")
	l.row("26")
	l.fingerprint(f1, f2)
	l.cd("hostile")
	l.git("switch", "-q", "s7")
	l.row("26b")
	os.Unsetenv("GIT_EXTERNAL_DIFF")
	l.cd(l.w)
	l.sh("cp", "-R", "origin", "grafted")
	l.cd("grafted")
	l.git("switch", "-qc", "s26c", "s7")
	l.edit("app.js", "line 77", "line 77 later")
	l.git("commit", "-qam", "later")
	l.write(".git/info/grafts", l.rev("HEAD")+" "+l.rev("s2")+"\n")
	l.row("26c")
	l.cd(l.w)
	l.sh("cp", "-R", "origin", "replaced")
	l.cd("replaced")
	l.git("switch", "-qc", "s26d", "s7")
	l.edit("app.js", "line 77", "line 77 later")
	l.git("commit", "-qam", "later")
	l.git("replace", "--graft", "HEAD", "s2")
	l.row("26d")

	l.cd("origin")
	l.git("switch", "-qc", "ws", m)
	l.edit("app.js", "line 15", "line  15")
	l.git("commit", "-qam", "spacing fix")
	ws := l.rev("HEAD")
	l.git("switch", "-qc", "s27", m)
	l.git("merge", "-q", "--no-ff", "ws", "-m", "merge spacing fix")
	l.fingerprint(ws)
	l.row("27")
	l.fingerprint(f1, ws)
	l.row("27b")
	l.git("switch", "-qc", "ws2", m)
	l.edit("app.js", "line 16", "line 16 tmp")
	l.git("commit", "-qam", "spacing, step one")
	l.edit("app.js", "line 16 tmp", "line  16")
	l.git("commit", "-qam", "spacing, step two")
	l.fingerprint("ws2~1", "ws2")
	l.git("switch", "-qc", "s27b", m)
	l.git("merge", "-q", "--squash", "ws2")
	l.git("commit", "-qm", "squash of the spacing steps")
	l.row("27c")

	l.fingerprint(f1, f2)
	l.git("switch", "-qc", "s28", s7)
	l.write("app.js", strings.Join(l.read("app.js"), "\n")+"\nline 10\nline 20\n")
	l.git("commit", "-qam", "two lines at the end")
	l.editAt(81, "app.js", "line 10", "line 10 fixed")
	l.git("commit", "-qam", "edit of fix one, other place")
	l.editAt(82, "app.js", "line 20", "line 20 fixed")
	l.git("commit", "-qam", "edit of fix two, other place")
	l.row("28")
	l.git("switch", "-qc", "old", base)
	l.edit("app.js", "line 33", "line 33 guarded")
	l.git("commit", "-qam", "guard added long ago")
	l.edit("app.js", "line 33 guarded", "line 33")
	l.edit("app.js", "line 34", "line 34 refactored")
	l.git("commit", "-qam", "refactor that drops the guard")
	regressed := l.rev("HEAD")
	l.edit("app.js", "line 33", "line 33 guarded")
	l.git("commit", "-qam", "guard again")
	l.fingerprint(l.rev("HEAD"))
	l.git("switch", "-q", "--detach", regressed)
	l.row("29")

	l.git("switch", "-qc", "dbg", m)
	l.edit("app.js", "line 45", "line 45 debug")
	l.git("commit", "-qam", "debug log")
	l.edit("app.js", "line 46", "line 46 fixed")
	l.git("commit", "-qam", "the fix")
	l.edit("app.js", "line 45 debug", "line 45")
	l.git("commit", "-qam", "debug log removed")
	l.fingerprint(l.rev("HEAD~2"), l.rev("HEAD~1"), l.rev("HEAD"))
	l.git("switch", "-qc", "s30", m)
	l.git("merge", "-q", "--no-ff", "dbg", "-m", "merge with debug")
	l.row("30")
	l.git("switch", "-qc", "dbg2", m)
	l.edit("app.js", "line 45", "line 45 debug")
	l.git("commit", "-qam", "debug log")
	d1 := l.rev("HEAD")
	l.edit("app.js", "line 75", "line 75 unrelated")
	l.git("commit", "-qam", "unrelated work")
	l.edit("app.js", "line 46", "line 46 fixed")
	l.git("commit", "-qam", "the fix")
	d2 := l.rev("HEAD")
	l.edit("app.js", "line 45 debug", "line 45")
	l.git("commit", "-qam", "debug log removed")
	l.fingerprint(d1, d2, l.rev("HEAD"))
	l.git("switch", "-qc", "s30b", m)
	l.git("merge", "-q", "--no-ff", "dbg2", "-m", "merge with debug")
	l.row("30b")
	l.git("switch", "-qc", "empty", m)
	l.git("commit", "-q", "--allow-empty", "-m", "empty")
	l.fpRow("31", "HEAD")
	l.git("switch", "-qc", "net0", m)
	l.edit("app.js", "line 50", "line 50 x")
	l.git("commit", "-qam", "x")
	l.edit("app.js", "line 50 x", "line 50 y")
	l.git("commit", "-qam", "y")
	l.edit("app.js", "line 50 y", "line 50")
	l.git("commit", "-qam", "back")
	l.fpRow("31b", "HEAD~2", "HEAD~1", "HEAD")

	tampered := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	l.git("switch", "-q", "s2")
	l.fingerprint(f1, f2)
	l.fp.Commits[1].PatchID = tampered
	l.row("32")
	l.git("switch", "-q", "s3")
	l.fingerprint(f1, f2)
	l.fp.Commits[0].PatchID = tampered
	l.row("32b")
	l.git("switch", "-qc", "s32c", "s2")
	l.git("revert", "--no-edit", f1)
	l.fingerprint(f1, f2)
	l.fp.Commits[0].RevertID = tampered
	l.row("32c")
	l.git("switch", "-q", "s3")
	l.fingerprint(f1, f2)
	l.fp.ChangePatchID = tampered
	l.row("32d")
	l.fingerprint(f1, f2)
	l.fp.ChangeRevertID = tampered
	l.row("32e")
	l.git("switch", "-q", "s2")
	l.fingerprint(f1, f2)
	l.fp.Algorithm = "v1"
	l.row("33")
	l.fingerprint(f1, f2)
	l.target = "1111111111111111111111111111111111111111"
	l.row("34")
	l.target = "HEAD"

	l.cd(l.w)
	l.git("clone", "-q", "--single-branch", "--branch", "s5", "file://"+l.w+"/origin", "single")
	l.cd("single")
	l.row("35")
	l.cd("origin")
	l.fingerprint(base, f1)
	l.cd("single")
	l.row("35b")
	l.cd(l.w)
	l.git("init", "-q", "-b", "main", "one")
	l.cd("one")
	l.git("fetch", "-q", "file://"+l.w+"/origin", f1)
	l.git("reset", "-q", "--hard", "FETCH_HEAD")
	l.cd("origin")
	l.fingerprint(f1, f2)
	l.fp.Commits[1].PatchID = tampered
	l.cd("one")
	l.row("35c")

	l.cd("origin")
	l.fingerprint(f1)
	l.git("switch", "-qc", "s36", m)
	l.edit("app.js", "line 12", "line 12 nearby")
	l.git("commit", "-qam", "work two lines from the fix")
	l.git("cherry-pick", f1)
	l.row("36")

	shim(l)
	l.git("switch", "-q", "s7")
	l.fingerprint(f1, f2)
	failing(l, "independent", "37")
	failing(l, "walk", "37b")
	failing(l, "shallowread", "37c")

	l.git("switch", "-qc", "bin", m)
	l.write("logo.png", "PNG\x00one\n")
	l.git("add", "logo.png")
	l.git("commit", "-qm", "binary file")
	l.fpRow("38", "HEAD")
	l.git("switch", "-qc", "bin2", m)
	var data strings.Builder
	data.WriteString("PNG\x00head\n")
	for i := 1; i <= 9; i++ {
		fmt.Fprintf(&data, "row %d\n", i)
	}
	l.write("data.bin", data.String())
	l.git("add", "data.bin")
	l.git("commit", "-qm", "file with a NUL byte")
	l.edit("data.bin", "row 5", "row 5 fixed")
	l.git("commit", "-qam", "text line changed")
	l.fingerprint("HEAD")
	l.row("38b")

	l.git("switch", "-qc", "dup", m)
	l.edit("app.js", "line 52", "line 52\nguard()")
	l.git("commit", "-qam", "guard one")
	l.edit("app.js", "line 72", "line 72\nguard()")
	l.git("commit", "-qam", "guard two")
	u1, u2 := l.rev("HEAD~1"), l.rev("HEAD")
	l.fingerprint(u1, u2)
	l.git("switch", "-qc", "s39a", m)
	l.gitAt("2026-01-02T00:00:00Z", "cherry-pick", u1)
	l.row("39a")
	l.git("switch", "-qc", "s39b", "dup")
	l.git("revert", "--no-edit", u2)
	l.row("39b")
	l.git("switch", "-qc", "s39c", m)
	l.gitAt("2026-01-02T00:00:00Z", "cherry-pick", u1, u2)
	l.row("39c")
	l.git("switch", "-qc", "mv", m)
	l.edit("app.js", "line 52", "line 52\nguard()")
	l.git("commit", "-qam", "guard added")
	v1 := l.rev("HEAD")
	var moved []string
	for _, line := range l.read("app.js") {
		if line != "guard()" {
			moved = append(moved, line)
		}
	}
	l.write("app.js", strings.Join(moved, "\n")+"\n")
	l.edit("app.js", "line 72", "line 72\nguard()")
	l.git("commit", "-qam", "guard moved")
	l.fingerprint(v1, "HEAD")
	l.git("switch", "-qc", "s39d", v1)
	l.git("revert", "--no-edit", v1)
	l.row("39d")
	l.fingerprint(u1, u2)
	l.git("switch", "-qc", "r39", "dup")
	l.git("revert", "--no-edit", u2)
	l.git("switch", "-qc", "p39", "dup")
	l.edit("app.js", "line 30", "line 30\nguard()")
	l.git("commit", "-qam", "guard again, elsewhere")
	l.git("switch", "-qc", "s39e", "r39")
	l.git("merge", "-q", "--no-edit", "p39")
	l.row("39e")
}

func removeObject(l *lab, sha string) {
	l.t.Helper()
	if err := os.Remove(filepath.Join(l.dir, ".git", "objects", sha[:2], sha[2:])); err != nil {
		l.t.Fatal(err)
	}
}

// shim puts a git in front of the real one that fails the command chosen by LAB_FAIL.
func shim(l *lab) {
	l.t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		l.t.Fatal(err)
	}
	dir := filepath.Join(l.w, "shim")
	os.MkdirAll(dir, 0o755)
	script := `#!/bin/sh
case "$LAB_FAIL:$*" in
  independent:*"merge-base --independent"*) exit 128;;
  walk:*"--not"*) ;;
  walk:*"rev-list "[0-9a-f]*) exit 128;;
  shallowread:*"--is-shallow-repository"*) exit 128;;
esac
exec "` + real + `" "$@"
`
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755); err != nil {
		l.t.Fatal(err)
	}
}

func failing(l *lab, what, id string) {
	path := os.Getenv("PATH")
	os.Setenv("PATH", filepath.Join(l.w, "shim")+string(os.PathListSeparator)+path)
	os.Setenv("LAB_FAIL", what)
	l.row(id)
	os.Setenv("PATH", path)
	os.Unsetenv("LAB_FAIL")
}

func TestGoldenPatchID(t *testing.T) {
	rows, err := contract.Table("## 7.", "#", "Scenario", "History")
	if err != nil {
		t.Fatal(err)
	}
	if rows[0][0] != "0" || !strings.Contains(rows[0][2], golden) {
		t.Fatalf("the contract no longer pins %s in scenario 0: %v", golden, rows[0])
	}
}

func TestRefusalMessage(t *testing.T) {
	if got := (&Refusal{Reason: "empty association"}).Error(); got != "empty association" {
		t.Errorf("got %q", got)
	}
	if got := (&Refusal{Reason: "empty change", Commit: "abc"}).Error(); got != "empty change on abc" {
		t.Errorf("got %q", got)
	}
}
