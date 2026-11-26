// Package trace implements sections 3 and 4 of docs/CONTRACT-FIX-TRACEABILITY.md: an association's
// fingerprint and its three checks against a target revision.
package trace

import (
	"bytes"
	"sort"
	"strconv"
	"strings"

	"github.com/kindware-dev/planish-cli/cli/internal/git"
)

// Version is the algorithm version stored with every fingerprint and result.
const Version = "v2"

// Commit is one associated commit's ids; a merge commit has none.
type Commit struct {
	SHA      string `json:"sha"`
	PatchID  string `json:"patch_id,omitempty"`
	RevertID string `json:"revert_id,omitempty"`
	Merge    bool   `json:"merge,omitempty"`
}

// Fingerprint is computed once where the commits are, then stored by Planish.
type Fingerprint struct {
	Algorithm      string   `json:"algorithm"`
	GitVersion     string   `json:"git_version"`
	Commits        []Commit `json:"commits"`
	ChangePatchID  string   `json:"change_patch_id,omitempty"`
	ChangeRevertID string   `json:"change_revert_id,omitempty"`
}

// Refusal is a fingerprint that cannot be computed. Nothing partial is ever returned with it.
type Refusal struct {
	Reason string
	Commit string
}

func (r *Refusal) Error() string {
	if r.Commit == "" {
		return r.Reason
	}
	return r.Reason + " on " + r.Commit
}

func (f *Fingerprint) hasMerge() bool {
	for _, c := range f.Commits {
		if c.Merge {
			return true
		}
	}
	return false
}

func shallow(dir string) string {
	v, err := git.Line(dir, "rev-parse", "--is-shallow-repository")
	if err != nil || (v != "true" && v != "false") {
		return "error"
	}
	return v
}

// historyState is "full", "shallow" or "error"; a shallow clone is unshallowed once.
func historyState(dir string) string {
	s := shallow(dir)
	if s == "true" {
		git.Run(dir, nil, "fetch", "-q", "--unshallow")
		s = shallow(dir)
	}
	switch s {
	case "false":
		return "full"
	case "true":
		return "shallow"
	}
	return "error"
}

func emptyTree(dir string) (string, error) {
	out, err := git.Run(dir, []byte{}, "hash-object", "-t", "tree", "--stdin")
	return strings.TrimSpace(string(out)), err
}

func parents(dir, sha string) ([]string, error) {
	l, err := git.Line(dir, "rev-list", "--parents", "-n", "1", sha)
	if err != nil {
		return nil, err
	}
	f := strings.Fields(l)
	if len(f) == 0 {
		return nil, &git.Error{Args: []string{"rev-list", "--parents", sha}, Code: 0, Stderr: "no output"}
	}
	return f[1:], nil
}

func base(ps []string, empty string) string {
	if len(ps) == 0 {
		return empty
	}
	return ps[0]
}

func patchID(dir string, diff []byte) (string, error) {
	out, err := git.Run(dir, diff, "patch-id", "--stable")
	if err != nil {
		return "", err
	}
	f := strings.Fields(string(out))
	if len(f) == 0 {
		return "", nil
	}
	return f[0], nil
}

// ids gives the patch-id and revert id of the diff from..to (section 3.4).
func ids(dir, from, to string) (p, r string, err error) {
	diff, err := git.Run(dir, nil, append(append([]string{}, git.Diff...), from, to)...)
	if err != nil {
		return "", "", &Refusal{Reason: "git error"}
	}
	if len(diff) == 0 {
		return "", "", &Refusal{Reason: "empty change"}
	}
	if bytes.IndexByte(diff, 0) >= 0 {
		return "", "", &Refusal{Reason: "binary content"}
	}
	inverse, err := git.Run(dir, nil, append(append([]string{}, git.Diff...), to, from)...)
	if err != nil {
		return "", "", &Refusal{Reason: "git error"}
	}
	if p, err = patchID(dir, diff); err != nil {
		return "", "", &Refusal{Reason: "git error"}
	}
	if r, err = patchID(dir, inverse); err != nil {
		return "", "", &Refusal{Reason: "git error"}
	}
	if p == "" || r == "" {
		return "", "", &Refusal{Reason: "empty patch-id"}
	}
	return p, r, nil
}

// whole gives the whole-change ids, or empty ids when the association is not consecutive
// (section 3.5). shas are in fingerprint order.
func whole(dir string, shas []string, empty string) (p, r string, err error) {
	first, last := shas[0], shas[len(shas)-1]
	ps, err := parents(dir, first)
	if err != nil {
		return "", "", &Refusal{Reason: "git error"}
	}
	out, err := git.Run(dir, nil, append([]string{"rev-list", last, "--not"}, ps...)...)
	if err != nil {
		return "", "", &Refusal{Reason: "git error"}
	}
	got := strings.Fields(string(out))
	want := append([]string{}, shas...)
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, " ") != strings.Join(want, " ") {
		return "", "", nil
	}
	return ids(dir, base(ps, empty), last)
}

// Compute fingerprints the association given by revs in the repository at dir (section 3).
func Compute(dir string, revs []string) (*Fingerprint, error) {
	if len(revs) == 0 {
		return nil, &Refusal{Reason: "empty association"}
	}
	switch historyState(dir) {
	case "full":
	case "shallow":
		return nil, &Refusal{Reason: "shallow history"}
	default:
		return nil, &Refusal{Reason: "git error", Commit: "the repository"}
	}
	empty, err := emptyTree(dir)
	if err != nil {
		return nil, &Refusal{Reason: "git error", Commit: "the empty tree"}
	}
	type entry struct {
		count int
		sha   string
	}
	seen := map[string]bool{}
	var entries []entry
	for _, rev := range revs {
		n, err := git.Line(dir, "rev-list", "--count", rev)
		if err != nil {
			return nil, &Refusal{Reason: "git error", Commit: rev}
		}
		sha, err := git.Line(dir, "rev-parse", "-q", "--verify", rev+"^{commit}")
		if err != nil {
			return nil, &Refusal{Reason: "git error", Commit: rev}
		}
		count, err := strconv.Atoi(n)
		if err != nil {
			return nil, &Refusal{Reason: "git error", Commit: rev}
		}
		if !seen[sha] {
			seen[sha] = true
			entries = append(entries, entry{count, sha})
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].count != entries[j].count {
			return entries[i].count < entries[j].count
		}
		return entries[i].sha < entries[j].sha
	})
	version, _ := git.Line(dir, "--version")
	fp := &Fingerprint{Algorithm: Version, GitVersion: version}
	var shas []string
	for _, e := range entries {
		shas = append(shas, e.sha)
		ps, err := parents(dir, e.sha)
		if err != nil {
			return nil, &Refusal{Reason: "git error", Commit: e.sha}
		}
		if len(ps) > 1 {
			fp.Commits = append(fp.Commits, Commit{SHA: e.sha, Merge: true})
			continue
		}
		p, r, err := ids(dir, base(ps, empty), e.sha)
		if err != nil {
			return nil, &Refusal{Reason: err.(*Refusal).Reason, Commit: e.sha}
		}
		fp.Commits = append(fp.Commits, Commit{SHA: e.sha, PatchID: p, RevertID: r})
	}
	if !fp.hasMerge() {
		p, r, err := whole(dir, shas, empty)
		if err != nil {
			return nil, &Refusal{Reason: err.(*Refusal).Reason, Commit: "the whole change"}
		}
		fp.ChangePatchID, fp.ChangeRevertID = p, r
	}
	return fp, nil
}
