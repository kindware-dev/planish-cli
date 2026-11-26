package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/kindware-dev/planish-cli/cli/internal/api"
	"github.com/kindware-dev/planish-cli/cli/internal/git"
	"github.com/kindware-dev/planish-cli/cli/internal/trace"
)

var fullSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)

// pairs collects repeated NAME=VALUE flags.
type pairs map[string]string

func (p pairs) String() string { return "" }

func (p pairs) Set(v string) error {
	name, value, ok := strings.Cut(v, "=")
	if !ok || name == "" || value == "" {
		return fmt.Errorf("expected NAME=VALUE, got %q", v)
	}
	p[name] = value
	return nil
}

type work struct {
	Repository   string `json:"repository"`
	Target       string `json:"target"`
	Associations []association
}

type association struct {
	ID          string             `json:"id"`
	Report      string             `json:"report"`
	Repository  string             `json:"repository"`
	Revision    int                `json:"revision"`
	Commits     []string           `json:"commits"`
	Fingerprint *trace.Fingerprint `json:"fingerprint"`
}

// resultItem is one check sent to Planish; a fingerprint computed for an association that had none goes with it.
type resultItem struct {
	Association string             `json:"association"`
	Revision    int                `json:"revision"`
	Target      string             `json:"target"`
	History     string             `json:"history"`
	Patch       string             `json:"patch"`
	Revert      string             `json:"revert"`
	Evidence    map[string]any     `json:"evidence"`
	Algorithm   string             `json:"algorithm"`
	CLIVersion  string             `json:"cli_version"`
	GitVersion  string             `json:"git_version"`
	CheckedAt   string             `json:"checked_at"`
	Fingerprint *trace.Fingerprint `json:"fingerprint,omitempty"`
}

// checkAssociation fingerprints a when it has no fingerprint yet, then checks it against target in dir.
func checkAssociation(dir string, a association, target string) resultItem {
	fp, computed := a.Fingerprint, (*trace.Fingerprint)(nil)
	if fp == nil {
		if f, err := trace.Compute(dir, a.Commits); err == nil {
			fp, computed = f, f
		}
	}
	res := trace.Check(dir, fp, a.Commits, target)
	return resultItem{
		Association: a.ID, Revision: a.Revision, Target: target,
		History: res.History, Patch: res.Patch, Revert: res.Revert,
		Evidence:  map[string]any{"commits": res.Commits, "change": res.Change},
		Algorithm: res.Algorithm, CLIVersion: version, GitVersion: res.GitVersion, CheckedAt: res.CheckedAt,
		Fingerprint: computed,
	}
}

// sendResults posts in batches; a refused batch is resent one result at a time, so that one stale
// association does not drop the others.
func sendResults(c *api.Client, path string, items []resultItem) (sent int, failures []string, err error) {
	for start := 0; start < len(items); start += 100 {
		batch := items[start:min(start+100, len(items))]
		e := c.Do("POST", path, map[string]any{"results": batch}, nil)
		var refused *api.Error
		switch {
		case e == nil:
			sent += len(batch)
			continue
		case !errors.As(e, &refused) || refused.Status >= 500:
			return sent, failures, e
		}
		for _, item := range batch {
			if e := c.Do("POST", path, map[string]any{"results": []resultItem{item}}, nil); e != nil {
				if !errors.As(e, &refused) || refused.Status >= 500 {
					return sent, failures, e
				}
				failures = append(failures, fmt.Sprintf("%s: %s", item.Association, refused.Detail))
				continue
			}
			sent++
		}
	}
	return sent, failures, nil
}

func deploy(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("deploy", flag.ContinueOnError)
	fs.SetOutput(stderr)
	server := fs.String("server", os.Getenv("PLANISH_URL"), "Planish server URL (or PLANISH_URL)")
	environment := fs.String("environment", "", "declared environment deployed to")
	delivery := fs.String("delivery-id", "", "unique per deployment attempt, such as the CI run and its attempt")
	revisions, clones := pairs{}, pairs{}
	fs.Var(revisions, "revision", "REPOSITORY=COMMIT deployed (repeat for several repositories)")
	fs.Var(clones, "clone", "REPOSITORY=DIRECTORY of a full clone to check in (default: . for a single repository)")
	provider := fs.String("ci-provider", "", "CI provider, shown with the deployment")
	pipeline := fs.String("pipeline", "", "CI pipeline")
	run := fs.String("run", "", "CI run")
	digest := fs.String("artifact-digest", "", "digest of what was deployed")
	ciTime := fs.String("ci-time", "", "time the CI deployed, ISO 8601 (shown, never compared)")
	strict := fs.Bool("strict", false, "fail (exit 1) when Planish cannot be reached or refuses; by default only warn")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *environment == "" || *delivery == "" || len(revisions) == 0 || fs.NArg() > 0 {
		return usage(stderr, "deploy needs --environment, --delivery-id and at least one --revision")
	}
	if len(clones) == 0 && len(revisions) == 1 {
		for name := range revisions {
			clones[name] = "."
		}
	}
	for name, rev := range revisions {
		if fullSHA.MatchString(rev) {
			continue
		}
		dir, ok := clones[name]
		if !ok {
			return usage(stderr, fmt.Sprintf("--revision %s=%s is not a full SHA, and %s has no --clone to resolve it in", name, rev, name))
		}
		sha, err := git.Line(dir, "rev-parse", "--verify", rev+"^{commit}")
		if err != nil {
			return usage(stderr, fmt.Sprintf("--revision %s=%s is neither a full SHA nor a commit of its clone", name, rev))
		}
		revisions[name] = sha
	}
	c, err := api.New(*server, os.Getenv("PLANISH_CI_KEY"))
	if err != nil {
		return usage(stderr, err.Error()+" (the CI key goes in PLANISH_CI_KEY)")
	}

	summary := map[string]any{"delivery_id": *delivery}
	fail := func(err error) int {
		summary["error"] = err.Error()
		emit(stdout, summary)
		if *strict {
			fmt.Fprintln(stderr, "planish deploy: "+err.Error())
			return 1
		}
		fmt.Fprintln(stderr, "planish deploy: warning: "+err.Error()+" (the deployment itself is not affected)")
		return 0
	}
	var answer struct {
		Created bool   `json:"created"`
		Work    []work `json:"work"`
	}
	body := map[string]any{"delivery_id": *delivery, "environment": *environment, "revisions": revisions,
		"ci_provider": *provider, "pipeline": *pipeline, "run": *run, "artifact_digest": *digest, "ci_time": *ciTime}
	if err := c.Do("POST", "/v1/deployments", body, &answer); err != nil {
		return fail(err)
	}
	summary["created"] = answer.Created

	var items []resultItem
	var skipped []string
	for _, w := range answer.Work {
		dir, ok := clones[w.Repository]
		if !ok {
			if len(w.Associations) > 0 {
				skipped = append(skipped, w.Repository)
			}
			continue
		}
		for _, a := range w.Associations {
			items = append(items, checkAssociation(dir, a, w.Target))
		}
	}
	sort.Strings(skipped)
	summary["checked"] = len(items)
	summary["repositories_without_clone"] = skipped
	sent, failures, err := sendResults(c, "/v1/results", items)
	summary["sent"] = sent
	summary["refused"] = failures
	if err != nil {
		return fail(err)
	}
	emit(stdout, summary)
	if len(failures) > 0 && *strict {
		return 1
	}
	return 0
}
