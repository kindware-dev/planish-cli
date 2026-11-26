package main

import (
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"sort"
	"strings"

	"github.com/kindware-dev/planish-cli/cli/internal/api"
	"github.com/kindware-dev/planish-cli/cli/internal/git"
	"github.com/kindware-dev/planish-cli/cli/internal/trace"
)

// appPath is /v1/apps/<workspace>/<app>, from "workspace/app".
func appPath(ref string) (string, error) {
	workspace, app, ok := strings.Cut(ref, "/")
	if !ok || workspace == "" || app == "" || strings.Contains(app, "/") {
		return "", fmt.Errorf("--app is WORKSPACE/APP, got %q", ref)
	}
	return "/v1/apps/" + url.PathEscape(workspace) + "/" + url.PathEscape(app), nil
}

// resolve turns commits and ranges (A..B) into full SHAs, in the order given, without duplicates.
func resolve(dir string, revs []string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, rev := range revs {
		var shas []string
		if strings.Contains(rev, "..") {
			lines, err := git.Line(dir, "rev-list", "--reverse", rev)
			if err != nil || lines == "" {
				return nil, fmt.Errorf("%s is not a range with commits in %s", rev, dir)
			}
			shas = strings.Fields(lines)
		} else {
			sha, err := git.Line(dir, "rev-parse", "--verify", rev+"^{commit}")
			if err != nil {
				return nil, fmt.Errorf("%s is not a commit of %s", rev, dir)
			}
			shas = []string{sha}
		}
		for _, sha := range shas {
			if !seen[sha] {
				seen[sha] = true
				out = append(out, sha)
			}
		}
	}
	return out, nil
}

func memberClient(server string, stderr io.Writer) (*api.Client, int) {
	c, err := api.New(server, os.Getenv("PLANISH_TOKEN"))
	if err != nil {
		return nil, usage(stderr, err.Error()+" (the personal token goes in PLANISH_TOKEN)")
	}
	return c, 0
}

func link(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("link", flag.ContinueOnError)
	fs.SetOutput(stderr)
	server := fs.String("server", os.Getenv("PLANISH_URL"), "Planish server URL (or PLANISH_URL)")
	app := fs.String("app", os.Getenv("PLANISH_APP"), "WORKSPACE/APP (or PLANISH_APP)")
	repository := fs.String("repository", os.Getenv("PLANISH_REPOSITORY"), "declared repository name (or PLANISH_REPOSITORY)")
	dir := fs.String("repo", ".", "directory of the clone")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() < 2 || *repository == "" {
		return usage(stderr, "link needs --repository, a report id and at least one commit or range")
	}
	base, err := appPath(*app)
	if err != nil {
		return usage(stderr, err.Error())
	}
	report, revs := fs.Arg(0), fs.Args()[1:]
	commits, err := resolve(*dir, revs)
	if err != nil {
		return usage(stderr, err.Error())
	}
	c, code := memberClient(*server, stderr)
	if c == nil {
		return code
	}
	failed := func(err error) int {
		fmt.Fprintln(stderr, "planish link: "+err.Error())
		return 1
	}

	fp, fpErr := trace.Compute(*dir, commits)
	body := map[string]any{"repository": *repository, "commits": commits}
	if fpErr == nil {
		body["fingerprint"] = fp
	}
	var created association
	if err := c.Do("POST", base+"/reports/"+url.PathEscape(report)+"/associations", body, &created); err != nil {
		return failed(err)
	}

	var latest struct {
		Environments map[string]*struct {
			Revisions map[string]string `json:"revisions"`
		} `json:"environments"`
	}
	if err := c.Do("GET", base+"/deployments/latest", nil, &latest); err != nil {
		return failed(err)
	}
	created.Fingerprint = nil
	if fpErr == nil {
		created.Fingerprint = fp
	}
	var items []resultItem
	checked, notHere := []string{}, []string{}
	names := make([]string, 0, len(latest.Environments))
	for name := range latest.Environments {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		env := latest.Environments[name]
		if env == nil || env.Revisions[*repository] == "" {
			continue
		}
		target := env.Revisions[*repository]
		if _, err := git.Run(*dir, nil, "cat-file", "-e", target+"^{commit}"); err != nil {
			notHere = append(notHere, name)
			continue
		}
		item := checkAssociation(*dir, created, target)
		item.Fingerprint = nil // sent with the association already
		items = append(items, item)
		checked = append(checked, name)
	}
	summary := map[string]any{"association": created.ID, "report": report, "commits": commits, "checked_environments": checked, "deployed_revision_not_in_clone": notHere}
	if fpErr != nil {
		summary["fingerprint"] = "refused: " + fpErr.Error()
	}
	if len(items) > 0 {
		sent, refused, err := sendResults(c, base+"/results", items)
		summary["sent"], summary["refused"] = sent, refused
		if err != nil {
			emit(stdout, summary)
			return failed(err)
		}
	}
	emit(stdout, summary)
	return 0
}

func status(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(stderr)
	server := fs.String("server", os.Getenv("PLANISH_URL"), "Planish server URL (or PLANISH_URL)")
	app := fs.String("app", os.Getenv("PLANISH_APP"), "WORKSPACE/APP (or PLANISH_APP)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		return usage(stderr, "status needs one report id")
	}
	base, err := appPath(*app)
	if err != nil {
		return usage(stderr, err.Error())
	}
	c, code := memberClient(*server, stderr)
	if c == nil {
		return code
	}
	var out map[string]any
	if err := c.Do("GET", base+"/reports/"+url.PathEscape(fs.Arg(0))+"/traceability", nil, &out); err != nil {
		fmt.Fprintln(stderr, "planish status: "+err.Error())
		return 1
	}
	emit(stdout, out)
	return 0
}
