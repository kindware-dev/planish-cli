package trace

import (
	"errors"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/kindware-dev/planish-cli/cli/internal/git"
)

// Result values used by the evaluation rules.
const (
	Verified           = "verified"
	Partial            = "partial"
	NotAncestor        = "not ancestor"
	OriginalFound      = "original found"
	OtherIdentity      = "complete, other identity"
	None               = "none"
	FullRevert         = "full revert detected"
	PartialRevert      = "partial revert detected"
	Reintroduced       = "revert detected, then reintroduced"
	InverseOnly        = "inverse without application"
	NoneDetected       = "none detected in analysed history"
	GitError           = "impossible: git error"
	WrongRepository    = "impossible: wrong repository"
	ShallowHistory     = "impossible: shallow history"
	TargetUnknown      = "impossible: target unknown"
	CommitUnknown      = "impossible: commit unknown"
	NoFingerprint      = "impossible: no fingerprint"
	AlgorithmVersion   = "impossible: algorithm version"
	MergeInAssociation = "impossible: merge commit in association"
	Mismatch           = "impossible: fingerprint mismatch"
	SelfInverse        = "impossible: change identical to its inverse"
	DuplicatePatchID   = "impossible: duplicate patch-id in association"
	Concurrent         = "impossible: concurrent apply and revert"
)

// Events are the index commits carrying a commit's (or the change's) patch-id and revert id.
type Events struct {
	SHA          string   `json:"sha,omitempty"`
	PatchID      string   `json:"patch_id,omitempty"`
	RevertID     string   `json:"revert_id,omitempty"`
	Applications []string `json:"applications"`
	Reverts      []string `json:"reverts"`
}

// Result is the three checks against one target, with what they were computed from.
type Result struct {
	Target     string   `json:"target"`
	History    string   `json:"history"`
	Patch      string   `json:"patch"`
	Revert     string   `json:"revert"`
	Algorithm  string   `json:"algorithm"`
	GitVersion string   `json:"git_version"`
	CheckedAt  string   `json:"checked_at"`
	Commits    []Events `json:"commits,omitempty"`
	Change     *Events  `json:"change,omitempty"`
}

func ownRepository(dir string) string {
	bare, err := git.Line(dir, "rev-parse", "--is-bare-repository")
	if err != nil {
		return "error"
	}
	var top string
	if bare == "true" {
		top, err = git.Line(dir, "rev-parse", "--absolute-git-dir")
	} else {
		top, err = git.Line(dir, "rev-parse", "--show-toplevel")
	}
	if err != nil {
		return "error"
	}
	want, err := filepath.Abs(dir)
	if err == nil {
		want, err = filepath.EvalSymlinks(want)
	}
	if err != nil {
		return "error"
	}
	if top == want {
		return "yes"
	}
	return "no"
}

// ancestor reads exit 1 as "no" only when git wrote nothing to standard error: git 2.39 exits 1
// when the walk cannot read an object.
func ancestor(dir, c, t string) string {
	_, err := git.Run(dir, nil, "merge-base", "--is-ancestor", c, t)
	var e *git.Error
	switch {
	case err == nil:
		return "yes"
	case errors.As(err, &e) && e.Code == 1 && strings.TrimSpace(e.Stderr) == "":
		return "no"
	}
	return "error"
}

func duplicated(values []string) bool {
	seen := map[string]bool{}
	for _, v := range values {
		if v == "" {
			continue
		}
		if seen[v] {
			return true
		}
		seen[v] = true
	}
	return false
}

func union(a, b []string) []string {
	set := map[string]bool{}
	for _, s := range append(append([]string{}, a...), b...) {
		set[s] = true
	}
	var out []string
	for s := range set {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Check runs the three checks in the clone at dir against target. fp is nil when no fingerprint is
// stored; commits then gives the association's commits for the history check.
func Check(dir string, fp *Fingerprint, commits []string, target string) Result {
	res := Result{Target: target, CheckedAt: time.Now().UTC().Format(time.RFC3339)}
	res.GitVersion, _ = git.Line(dir, "--version")
	if fp != nil {
		res.Algorithm = fp.Algorithm
		commits = nil
		for _, c := range fp.Commits {
			commits = append(commits, c.SHA)
		}
	}
	all := func(v string) Result { res.History, res.Patch, res.Revert = v, v, v; return res }
	switch ownRepository(dir) {
	case "yes":
	case "no":
		return all(WrongRepository)
	default:
		return all(GitError)
	}
	switch historyState(dir) {
	case "full":
	case "shallow":
		return all(ShallowHistory)
	default:
		return all(GitError)
	}
	if _, err := git.Run(dir, nil, "cat-file", "-e", target+"^{commit}"); err != nil {
		return all(TargetUnknown)
	}
	if sha, err := git.Line(dir, "rev-parse", "--verify", target+"^{commit}"); err == nil {
		res.Target = sha
	}

	known := make([]bool, len(commits))
	yes, no, failed, unknown := 0, 0, false, false
	for i, c := range commits {
		if _, err := git.Run(dir, nil, "cat-file", "-e", c+"^{commit}"); err != nil {
			unknown = true
			continue
		}
		known[i] = true
		switch ancestor(dir, c, target) {
		case "yes":
			yes++
		case "no":
			no++
		default:
			failed = true
		}
	}
	switch {
	case failed:
		res.History = GitError
	case unknown:
		res.History = CommitUnknown
	case no == 0:
		res.History = Verified
	case yes > 0:
		res.History = Partial
	default:
		res.History = NotAncestor
	}
	both := func(v string) Result { res.Patch, res.Revert = v, v; return res }
	switch {
	case fp == nil:
		return both(NoFingerprint)
	case fp.Algorithm != Version:
		return both(AlgorithmVersion)
	case fp.hasMerge():
		return both(MergeInAssociation)
	}

	// Consistency: every commit present, and the whole change when all are.
	empty, err := emptyTree(dir)
	if err != nil {
		return both(GitError)
	}
	for i, c := range fp.Commits {
		if !known[i] {
			continue
		}
		ps, err := parents(dir, c.SHA)
		if err != nil {
			return both(GitError)
		}
		p, r, err := ids(dir, base(ps, empty), c.SHA)
		if err != nil {
			if err.(*Refusal).Reason == "git error" {
				return both(GitError)
			}
			p, r = "", ""
		}
		if p != c.PatchID || r != c.RevertID {
			return both(Mismatch)
		}
	}
	if !unknown {
		p, r, err := whole(dir, commits, empty)
		if err != nil {
			if err.(*Refusal).Reason == "git error" {
				return both(GitError)
			}
			p, r = "", "-"
		}
		if p != fp.ChangePatchID || r != fp.ChangeRevertID {
			return both(Mismatch)
		}
	}

	// Index: (patch-id, commit) of every non-merge commit reachable from the target.
	out, err := git.Pipeline(dir,
		[]string{"rev-list", "--no-merges", target},
		append(append([]string{}, git.Diff...), "--stdin", "--root", "--format=commit %H"),
		[]string{"patch-id", "--stable"},
	)
	if err != nil {
		return both(GitError)
	}
	index := map[string][]string{}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) == 2 {
			index[f[0]] = append(index[f[0]], f[1])
		}
	}
	found := func(id string) []string {
		if id == "" {
			return nil
		}
		return index[id]
	}

	// Patch: a patch-id carried by k associated commits needs k distinct occurrences.
	n := len(fp.Commits)
	var pids, rids []string
	for _, c := range fp.Commits {
		pids, rids = append(pids, c.PatchID), append(rids, c.RevertID)
	}
	own, any, enough := 0, 0, 0
	for _, c := range fp.Commits {
		m := len(found(c.PatchID))
		k := 0
		for _, p := range pids {
			if p == c.PatchID {
				k++
			}
		}
		if contains(found(c.PatchID), c.SHA) {
			own++
		}
		if m > 0 {
			any++
		}
		if m >= k {
			enough++
		}
	}
	switch {
	case own == n:
		res.Patch = OriginalFound
	case len(found(fp.ChangePatchID)) > 0 || enough == n:
		res.Patch = OtherIdentity
	case any > 0:
		res.Patch = Partial
	default:
		res.Patch = None
	}

	// Revert: per commit, the latest of its applications and inverses.
	selfInverse := fp.ChangePatchID != "" && fp.ChangePatchID == fp.ChangeRevertID
	duplicate := n > 1 && (duplicated(append(pids, fp.ChangePatchID)) || duplicated(append(rids, fp.ChangeRevertID)))
	reverted, reintroduced, orphan := 0, 0, 0
	concurrent, gitFailed := false, false
	for _, c := range fp.Commits {
		applies := union(found(c.PatchID), found(fp.ChangePatchID))
		reverts := union(found(c.RevertID), found(fp.ChangeRevertID))
		res.Commits = append(res.Commits, Events{SHA: c.SHA, PatchID: c.PatchID, RevertID: c.RevertID,
			Applications: nonNil(found(c.PatchID)), Reverts: nonNil(found(c.RevertID))})
		if c.PatchID == c.RevertID {
			selfInverse = true
			continue
		}
		if len(reverts) == 0 {
			continue
		}
		if len(applies) == 0 {
			orphan++
			continue
		}
		out, err := git.Run(dir, nil, append([]string{"rev-list"}, applies...)...)
		if err != nil {
			gitFailed = true
			continue
		}
		before := lines(out)
		var kept []string
		for _, r := range reverts {
			if before[r] {
				mine, err := git.Run(dir, nil, "rev-list", r)
				if err != nil {
					gitFailed = true
					continue
				}
				after := lines(mine)
				descends := false
				for _, a := range applies {
					if after[a] {
						descends = true
					}
				}
				if !descends {
					continue
				}
			}
			kept = append(kept, r)
		}
		if len(kept) == 0 {
			continue
		}
		latest, err := git.Run(dir, nil, append(append([]string{"merge-base", "--independent"}, applies...), kept...)...)
		if err != nil {
			gitFailed = true
			continue
		}
		lastApply, lastRevert := false, false
		for e := range lines(latest) {
			if contains(kept, e) {
				lastRevert = true
			} else {
				lastApply = true
			}
		}
		switch {
		case lastApply && lastRevert:
			concurrent = true
		case lastRevert:
			reverted++
		default:
			reintroduced++
		}
	}
	if fp.ChangePatchID != "" {
		res.Change = &Events{PatchID: fp.ChangePatchID, RevertID: fp.ChangeRevertID,
			Applications: nonNil(found(fp.ChangePatchID)), Reverts: nonNil(found(fp.ChangeRevertID))}
	}
	switch {
	case gitFailed:
		res.Revert = GitError
	case selfInverse:
		res.Revert = SelfInverse
	case duplicate:
		res.Revert = DuplicatePatchID
	case concurrent:
		res.Revert = Concurrent
	case reverted == n:
		res.Revert = FullRevert
	case reverted > 0:
		res.Revert = PartialRevert
	case reintroduced > 0:
		res.Revert = Reintroduced
	case orphan > 0:
		res.Revert = InverseOnly
	default:
		res.Revert = NoneDetected
	}
	return res
}

func lines(out []byte) map[string]bool {
	set := map[string]bool{}
	for _, l := range strings.Fields(string(out)) {
		set[l] = true
	}
	return set
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
