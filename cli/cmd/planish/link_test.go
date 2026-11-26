package main

import (
	"encoding/json"
	"strings"
	"testing"
)

const token = "bsp_test-personal-token"

func TestLinkSendsTheAssociationThenChecksItAgainstTheLatestDeployments(t *testing.T) {
	dir, fix, head := repo(t)
	f, srv := newFake(t)
	f.answer["POST /v1/apps/acme/kiddo/reports/r1/associations"] = func(body map[string]any) (int, any) {
		return 201, map[string]any{"id": "a1", "report": "r1", "repository": "web", "revision": 1, "commits": body["commits"], "fingerprint": body["fingerprint"]}
	}
	f.answer["GET /v1/apps/acme/kiddo/deployments/latest"] = func(map[string]any) (int, any) {
		return 200, map[string]any{"environments": map[string]any{
			"staging": map[string]any{"revisions": map[string]any{"web": head}},
			"prod":    map[string]any{"revisions": map[string]any{"web": strings.Repeat("f", 40)}},
			"dev":     nil,
		}}
	}
	f.answer["POST /v1/apps/acme/kiddo/results"] = func(map[string]any) (int, any) { return 201, nil }

	code, out, errs := runWith(t, map[string]string{"PLANISH_URL": srv.URL, "PLANISH_TOKEN": token},
		"link", "--app", "acme/kiddo", "--repository", "web", "--repo", dir, "r1", "HEAD~2..HEAD~1")
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errs)
	}
	sent := f.sent("/v1/apps/acme/kiddo/reports/r1/associations")[0]
	if sent.Auth != "Bearer "+token || sent.Body["commits"].([]any)[0] != fix || sent.Body["fingerprint"] == nil {
		t.Fatalf("association sent: %+v", sent)
	}
	results := f.sent("/v1/apps/acme/kiddo/results")[0].Body["results"].([]any)
	if len(results) != 1 {
		t.Fatalf("want one check (staging only), got %v", results)
	}
	r := results[0].(map[string]any)
	if r["target"] != head || r["history"] != "verified" || r["fingerprint"] != nil {
		t.Fatalf("result sent: %v", r)
	}
	var summary map[string]any
	json.Unmarshal([]byte(out), &summary)
	if summary["checked_environments"].([]any)[0] != "staging" || summary["deployed_revision_not_in_clone"].([]any)[0] != "prod" {
		t.Fatalf("summary: %s", out)
	}
	if strings.Contains(out+errs, token) {
		t.Fatal("the token appears in the output")
	}
}

func TestLinkShowsTheServersRefusal(t *testing.T) {
	dir, _, _ := repo(t)
	f, srv := newFake(t)
	f.answer["POST /v1/apps/acme/kiddo/reports/r1/associations"] = func(map[string]any) (int, any) {
		return 400, map[string]any{"code": "unknown_repository", "detail": "No repository 'web'. Declared: api."}
	}
	code, _, errs := runWith(t, map[string]string{"PLANISH_URL": srv.URL, "PLANISH_TOKEN": token},
		"link", "--app", "acme/kiddo", "--repository", "web", "--repo", dir, "r1", "HEAD~1")
	if code != 1 || !strings.Contains(errs, "No repository 'web'. Declared: api.") {
		t.Fatalf("exit %d: %s", code, errs)
	}
}

func TestLinkArgumentErrors(t *testing.T) {
	dir, _, _ := repo(t)
	env := map[string]string{"PLANISH_URL": "http://localhost:1", "PLANISH_TOKEN": token}
	for name, args := range map[string][]string{
		"bad app":        {"link", "--app", "kiddo", "--repository", "web", "--repo", dir, "r1", "HEAD"},
		"no repository":  {"link", "--app", "acme/kiddo", "--repo", dir, "r1", "HEAD"},
		"no commit":      {"link", "--app", "acme/kiddo", "--repository", "web", "--repo", dir, "r1"},
		"unknown commit": {"link", "--app", "acme/kiddo", "--repository", "web", "--repo", dir, "r1", "nope"},
		"empty range":    {"link", "--app", "acme/kiddo", "--repository", "web", "--repo", dir, "r1", "HEAD..HEAD"},
	} {
		if code, _, _ := runWith(t, env, args...); code != 2 {
			t.Errorf("%s: exit %d, want 2", name, code)
		}
	}
	if code, _, _ := runWith(t, map[string]string{"PLANISH_URL": "http://localhost:1", "PLANISH_TOKEN": ""},
		"link", "--app", "acme/kiddo", "--repository", "web", "--repo", dir, "r1", "HEAD"); code != 2 {
		t.Errorf("no token: exit %d, want 2", code)
	}
}

func TestStatusPrintsTheReportsTraceability(t *testing.T) {
	f, srv := newFake(t)
	f.answer["GET /v1/apps/acme/kiddo/reports/r1/traceability"] = func(map[string]any) (int, any) {
		return 200, map[string]any{"result": "met", "suggestion": map[string]any{"deployment": "run-7"}}
	}
	code, out, _ := runWith(t, map[string]string{"PLANISH_URL": srv.URL, "PLANISH_TOKEN": token}, "status", "--app", "acme/kiddo", "r1")
	var got map[string]any
	json.Unmarshal([]byte(out), &got)
	if code != 0 || got["result"] != "met" {
		t.Fatalf("exit %d: %s", code, out)
	}
	f.answer["GET /v1/apps/acme/kiddo/reports/r2/traceability"] = func(map[string]any) (int, any) { return 404, map[string]any{"detail": "Not found."} }
	if code, _, _ := runWith(t, nil, "status", "--app", "acme/kiddo", "r2"); code != 1 {
		t.Fatalf("unknown report: exit %d", code)
	}
}
