// Package git runs git with the environment and options pinned by section 3.0 of
// docs/CONTRACT-FIX-TRACEABILITY.md, and reports every exit status.
package git

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Diff is the contract's DIFF: every option that changes a diff's text is given explicitly.
var Diff = []string{
	"diff-tree", "-p", "-U0", "--full-index", "--text", "--no-renames", "--no-textconv", "--no-ext-diff",
	"--no-color", "--diff-algorithm=myers", "--indent-heuristic", "--inter-hunk-context=0",
}

var pinned = map[string]string{
	"GIT_CONFIG_NOSYSTEM":    "1",
	"GIT_CONFIG_GLOBAL":      os.DevNull,
	"GIT_NO_REPLACE_OBJECTS": "1",
	"GIT_GRAFT_FILE":         os.DevNull,
	"GIT_TERMINAL_PROMPT":    "0",
}

var unset = map[string]bool{"GIT_EXTERNAL_DIFF": true, "GIT_DIFF_OPTS": true}

// Error is a git command that could not start or exited with a non-zero status.
type Error struct {
	Args   []string
	Code   int // -1 when the command did not start
	Stderr string
}

func (e *Error) Error() string {
	return fmt.Sprintf("git %s: exit %d: %s", strings.Join(e.Args, " "), e.Code, strings.TrimSpace(e.Stderr))
}

func environment() []string {
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if unset[k] {
			continue
		}
		if _, ok := pinned[k]; ok {
			continue
		}
		env = append(env, kv)
	}
	for k, v := range pinned {
		env = append(env, k+"="+v)
	}
	return env
}

func command(dir string, args []string) *exec.Cmd {
	cmd := exec.Command("git", append([]string{"-c", "core.quotePath=true", "-c", "advice.graftFileDeprecated=false"}, args...)...)
	cmd.Dir = dir
	cmd.Env = environment()
	return cmd
}

func failure(args []string, err error, stderr *bytes.Buffer) error {
	code := -1
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code = exit.ExitCode()
	}
	return &Error{Args: args, Code: code, Stderr: stderr.String()}
}

// Run runs one git command in dir with stdin (nil for none) and returns its standard output.
func Run(dir string, stdin []byte, args ...string) ([]byte, error) {
	cmd := command(dir, args)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		return out.Bytes(), failure(args, err, &stderr)
	}
	return out.Bytes(), nil
}

// Line runs one git command and returns its output without the trailing newline.
func Line(dir string, args ...string) (string, error) {
	out, err := Run(dir, nil, args...)
	return strings.TrimRight(string(out), "\n"), err
}

// Pipeline connects the stages' standard streams like a shell pipe and fails when any stage fails,
// as `set -o pipefail` does. It returns the last stage's output.
func Pipeline(dir string, stages ...[]string) ([]byte, error) {
	cmds := make([]*exec.Cmd, len(stages))
	errs := make([]bytes.Buffer, len(stages))
	var out bytes.Buffer
	var ends []*os.File
	for i, args := range stages {
		cmds[i] = command(dir, args)
		cmds[i].Stderr = &errs[i]
	}
	for i := 0; i < len(cmds)-1; i++ {
		r, w, err := os.Pipe()
		if err != nil {
			return nil, &Error{Args: stages[i], Code: -1, Stderr: err.Error()}
		}
		cmds[i].Stdout, cmds[i+1].Stdin = w, r
		ends = append(ends, r, w)
	}
	cmds[len(cmds)-1].Stdout = &out
	started := 0
	var first error
	for i, cmd := range cmds {
		if err := cmd.Start(); err != nil {
			first = &Error{Args: stages[i], Code: -1, Stderr: err.Error()}
			break
		}
		started++
	}
	for _, f := range ends {
		f.Close()
	}
	for i := 0; i < started; i++ {
		if err := cmds[i].Wait(); err != nil && first == nil {
			first = failure(stages[i], err, &errs[i])
		}
	}
	if first != nil {
		return nil, first
	}
	return out.Bytes(), nil
}
