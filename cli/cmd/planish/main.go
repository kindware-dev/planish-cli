// Command planish computes fix-traceability fingerprints and checks (docs/CONTRACT-FIX-TRACEABILITY.md).
//
//	planish fingerprint [--repo DIR] COMMIT...
//	planish check [--repo DIR] --target REV (--fingerprint FILE | --commits C1,C2...)
//	planish deploy --environment ENV --delivery-id ID --revision REPO=SHA... [--clone REPO=DIR...] [--strict]
//	planish link --app WORKSPACE/APP --repository REPO [--repo DIR] REPORT COMMIT|RANGE...
//	planish status --app WORKSPACE/APP REPORT
//
// Output is JSON on standard output. Exit status: 0 computed (an "impossible" result included),
// 1 fingerprint refused or, with --strict, Planish unreachable or refusing, 2 bad arguments.
// The server comes from --server or PLANISH_URL; credentials only from the environment.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/kindware-dev/planish-cli/cli/internal/trace"
)

var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func usage(stderr io.Writer, msg string) int {
	fmt.Fprintln(stderr, msg)
	fmt.Fprintln(stderr, "usage: planish fingerprint [--repo DIR] COMMIT...")
	fmt.Fprintln(stderr, "       planish check [--repo DIR] --target REV (--fingerprint FILE | --commits C1,C2...)")
	fmt.Fprintln(stderr, "       planish deploy --environment ENV --delivery-id ID --revision REPO=SHA... [--clone REPO=DIR...] [--strict]")
	fmt.Fprintln(stderr, "       planish link --app WORKSPACE/APP --repository REPO [--repo DIR] REPORT COMMIT|RANGE...")
	fmt.Fprintln(stderr, "       planish status --app WORKSPACE/APP REPORT")
	return 2
}

func emit(stdout io.Writer, v any) {
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	enc.Encode(v)
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return usage(stderr, "missing command")
	}
	switch args[0] {
	case "version", "--version":
		fmt.Fprintln(stdout, version)
		return 0
	case "fingerprint":
		return fingerprint(args[1:], stdout, stderr)
	case "check":
		return check(args[1:], stdout, stderr)
	case "deploy":
		return deploy(args[1:], stdout, stderr)
	case "link":
		return link(args[1:], stdout, stderr)
	case "status":
		return status(args[1:], stdout, stderr)
	}
	return usage(stderr, "unknown command "+args[0])
}

func fingerprint(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("fingerprint", flag.ContinueOnError)
	fs.SetOutput(stderr)
	repo := fs.String("repo", ".", "repository directory")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() == 0 {
		return usage(stderr, "no commit given")
	}
	fp, err := trace.Compute(*repo, fs.Args())
	if err != nil {
		var r *trace.Refusal
		errors.As(err, &r)
		emit(stdout, map[string]any{"error": map[string]string{"reason": r.Reason, "commit": r.Commit}})
		fmt.Fprintln(stderr, "fingerprint refused: "+err.Error())
		return 1
	}
	emit(stdout, fp)
	return 0
}

func check(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	repo := fs.String("repo", ".", "repository directory")
	target := fs.String("target", "", "target revision")
	file := fs.String("fingerprint", "", "stored fingerprint (JSON from planish fingerprint)")
	commits := fs.String("commits", "", "associated commits, comma-separated, when no fingerprint is stored")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *target == "" || fs.NArg() > 0 || (*file == "") == (*commits == "") {
		return usage(stderr, "give --target and exactly one of --fingerprint or --commits")
	}
	var fp *trace.Fingerprint
	var list []string
	if *file != "" {
		data, err := os.ReadFile(*file)
		if err == nil {
			fp = &trace.Fingerprint{}
			err = json.Unmarshal(data, fp)
		}
		if err != nil || len(fp.Commits) == 0 {
			return usage(stderr, "unreadable fingerprint file "+*file)
		}
	} else {
		list = strings.Split(*commits, ",")
	}
	emit(stdout, trace.Check(*repo, fp, list, *target))
	return 0
}
