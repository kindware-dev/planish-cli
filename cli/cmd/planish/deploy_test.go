package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

const ciKey = "pl_ci_test-secret"

// fake is a Planish server that records what the CLI sends and answers from handlers keyed by path.
type fake struct {
	t        *testing.T
	mu       sync.Mutex
	requests []request
	answer   map[string]func(body map[string]any) (int, any)
}

type request struct {
	Method, Path, Auth string
	Body               map[string]any
}

func newFake(t *testing.T) (*fake, *httptest.Server) {
	f := &fake{t: t, answer: map[string]func(map[string]any) (int, any){}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		var body map[string]any
		json.Unmarshal(data, &body)
		f.mu.Lock()
		f.requests = append(f.requests, request{r.Method, r.URL.Path, r.Header.Get("Authorization"), body})
		f.mu.Unlock()
		handler, ok := f.answer[r.Method+" "+r.URL.Path]
		if !ok {
			w.WriteHeader(404)
			return
		}
		status, out := handler(body)
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(srv.Close)
	return f, srv
}

func (f *fake) sent(path string) []request {
	var out []request
	for _, r := range f.requests {
		if r.Path == path {
			out = append(out, r)
		}
	}
	return out
}

func workFor(target string, associations ...map[string]any) func(map[string]any) (int, any) {
	return func(map[string]any) (int, any) {
		return 201, map[string]any{"created": true, "work": []any{map[string]any{"repository": "web", "target": target, "associations": associations}}}
	}
}

func assoc(id string, commits ...string) map[string]any {
	return map[string]any{"id": id, "report": "r1", "repository": "web", "revision": 1, "commits": commits, "fingerprint": nil}
}

func runWith(t *testing.T, env map[string]string, args ...string) (int, string, string) {
	t.Helper()
	for k, v := range env {
		t.Setenv(k, v)
	}
	var out, errs bytes.Buffer
	code := run(args, &out, &errs)
	return code, out.String(), errs.String()
}

func deployArgs(dir string, extra ...string) []string {
	return append([]string{"deploy", "--environment", "staging", "--delivery-id", "run-7", "--revision", "web=HEAD", "--clone", "web=" + dir}, extra...)
}

func TestDeployChecksEveryAssociationAndSendsTheFingerprintItComputed(t *testing.T) {
	dir, fix, head := repo(t)
	f, srv := newFake(t)
	f.answer["POST /v1/deployments"] = workFor(head, assoc("a1", fix))
	f.answer["POST /v1/results"] = func(map[string]any) (int, any) { return 201, map[string]any{"recorded": 1} }

	code, out, errs := runWith(t, map[string]string{"PLANISH_URL": srv.URL, "PLANISH_CI_KEY": ciKey}, deployArgs(dir, "--run", "42")...)
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errs)
	}
	d := f.sent("/v1/deployments")[0]
	if d.Auth != "Bearer "+ciKey || d.Body["delivery_id"] != "run-7" || d.Body["run"] != "42" || d.Body["revisions"].(map[string]any)["web"] != head {
		t.Fatalf("deployment sent: %+v", d)
	}
	result := f.sent("/v1/results")[0].Body["results"].([]any)[0].(map[string]any)
	if result["association"] != "a1" || result["target"] != head || result["history"] != "verified" || result["patch"] != "original found" {
		t.Fatalf("result sent: %v", result)
	}
	if fp, ok := result["fingerprint"].(map[string]any); !ok || fp["algorithm"] != "v2" {
		t.Fatalf("no fingerprint sent with the result: %v", result)
	}
	if strings.Contains(out+errs, ciKey) {
		t.Fatal("the CI key appears in the output")
	}
}

func TestDeployWithAStoredFingerprintSendsNoneBack(t *testing.T) {
	dir, fix, head := repo(t)
	_, fp, _ := runWith(t, nil, "fingerprint", "--repo", dir, fix)
	var stored map[string]any
	json.Unmarshal([]byte(fp), &stored)
	f, srv := newFake(t)
	a := assoc("a1", fix)
	a["fingerprint"] = stored
	f.answer["POST /v1/deployments"] = workFor(head, a)
	f.answer["POST /v1/results"] = func(map[string]any) (int, any) { return 201, nil }
	runWith(t, map[string]string{"PLANISH_URL": srv.URL, "PLANISH_CI_KEY": ciKey}, deployArgs(dir)...)
	result := f.sent("/v1/results")[0].Body["results"].([]any)[0].(map[string]any)
	if _, ok := result["fingerprint"]; ok {
		t.Fatalf("a stored fingerprint was sent again: %v", result)
	}
}

func TestDeployCannotFingerprintAnEmptyCommitAndSaysSo(t *testing.T) {
	dir, _, head := repo(t)
	f, srv := newFake(t)
	f.answer["POST /v1/deployments"] = workFor(head, assoc("a1", head)) // HEAD is an empty commit
	f.answer["POST /v1/results"] = func(map[string]any) (int, any) { return 201, nil }
	runWith(t, map[string]string{"PLANISH_URL": srv.URL, "PLANISH_CI_KEY": ciKey}, deployArgs(dir)...)
	result := f.sent("/v1/results")[0].Body["results"].([]any)[0].(map[string]any)
	if result["patch"] != "impossible: no fingerprint" || result["revert"] != "impossible: no fingerprint" {
		t.Fatalf("got %v", result)
	}
}

func TestDeployReportsRepositoriesItHasNoCloneFor(t *testing.T) {
	dir, fix, head := repo(t)
	f, srv := newFake(t)
	f.answer["POST /v1/deployments"] = func(map[string]any) (int, any) {
		return 201, map[string]any{"created": true, "work": []any{
			map[string]any{"repository": "web", "target": head, "associations": []any{assoc("a1", fix)}},
			map[string]any{"repository": "api", "target": head, "associations": []any{assoc("a2", fix)}},
		}}
	}
	f.answer["POST /v1/results"] = func(map[string]any) (int, any) { return 201, nil }
	code, out, _ := runWith(t, map[string]string{"PLANISH_URL": srv.URL, "PLANISH_CI_KEY": ciKey},
		"deploy", "--environment", "staging", "--delivery-id", "run-7", "--revision", "web="+head, "--revision", "api="+head, "--clone", "web="+dir)
	var summary map[string]any
	json.Unmarshal([]byte(out), &summary)
	if code != 0 || summary["checked"] != 1.0 || summary["repositories_without_clone"].([]any)[0] != "api" {
		t.Fatalf("exit %d: %s", code, out)
	}
}

func TestDeployResendsOneByOneWhenABatchIsRefused(t *testing.T) {
	dir, fix, head := repo(t)
	f, srv := newFake(t)
	f.answer["POST /v1/deployments"] = workFor(head, assoc("stale", fix), assoc("fine", fix))
	f.answer["POST /v1/results"] = func(body map[string]any) (int, any) {
		for _, r := range body["results"].([]any) {
			if r.(map[string]any)["association"] == "stale" {
				return 409, map[string]any{"code": "stale_revision", "detail": "The association is at revision 2."}
			}
		}
		return 201, nil
	}
	code, out, _ := runWith(t, map[string]string{"PLANISH_URL": srv.URL, "PLANISH_CI_KEY": ciKey}, deployArgs(dir)...)
	var summary map[string]any
	json.Unmarshal([]byte(out), &summary)
	if code != 0 || summary["sent"] != 1.0 || !strings.Contains(summary["refused"].([]any)[0].(string), "revision 2") {
		t.Fatalf("exit %d: %s", code, out)
	}
	code, _, _ = runWith(t, nil, deployArgs(dir, "--strict")...)
	if code != 1 {
		t.Fatalf("--strict with a refused result: exit %d", code)
	}
}

func TestDeployNeverFailsThePipelineUnlessStrict(t *testing.T) {
	dir, _, _ := repo(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()
	env := map[string]string{"PLANISH_URL": url, "PLANISH_CI_KEY": ciKey}
	code, _, errs := runWith(t, env, deployArgs(dir)...)
	if code != 0 || !strings.Contains(errs, "warning: cannot reach") {
		t.Fatalf("unreachable: exit %d, %s", code, errs)
	}
	if code, _, _ = runWith(t, env, deployArgs(dir, "--strict")...); code != 1 {
		t.Fatalf("unreachable with --strict: exit %d", code)
	}
}

func TestDeployShowsTheServersRefusal(t *testing.T) {
	dir, _, _ := repo(t)
	f, srv := newFake(t)
	f.answer["POST /v1/deployments"] = func(map[string]any) (int, any) {
		return 400, map[string]any{"code": "unknown_environment", "detail": "No environment 'staging'. Declared: prod."}
	}
	code, _, errs := runWith(t, map[string]string{"PLANISH_URL": srv.URL, "PLANISH_CI_KEY": ciKey}, deployArgs(dir)...)
	if code != 0 || !strings.Contains(errs, "No environment 'staging'. Declared: prod.") {
		t.Fatalf("exit %d: %s", code, errs)
	}
}

func TestDeployArgumentErrorsAlwaysExit2(t *testing.T) {
	dir, _, _ := repo(t)
	cases := []struct {
		name string
		env  map[string]string
		args []string
	}{
		{"no server", map[string]string{"PLANISH_URL": "", "PLANISH_CI_KEY": ciKey}, deployArgs(dir)},
		{"no key", map[string]string{"PLANISH_URL": "http://localhost:1", "PLANISH_CI_KEY": ""}, deployArgs(dir)},
		{"no environment", map[string]string{"PLANISH_URL": "http://localhost:1", "PLANISH_CI_KEY": ciKey}, []string{"deploy", "--delivery-id", "x", "--revision", "web=HEAD"}},
		{"unresolvable revision", map[string]string{"PLANISH_URL": "http://localhost:1", "PLANISH_CI_KEY": ciKey}, deployArgs(dir, "--revision", "web=nope")},
		{"short sha without clone", map[string]string{"PLANISH_URL": "http://localhost:1", "PLANISH_CI_KEY": ciKey}, []string{"deploy", "--environment", "s", "--delivery-id", "x", "--revision", "web=abc", "--revision", "api=def"}},
	}
	for _, c := range cases {
		if code, _, _ := runWith(t, c.env, append(c.args, "--strict")...); code != 2 {
			t.Errorf("%s: exit %d, want 2", c.name, code)
		}
	}
}
