package git

import (
	"errors"
	"testing"
)

// A git that cannot start must never look like an exit status git uses for an answer (1 is "no").
func TestNotStartedIsNotAnAnswer(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	_, err := Run(".", nil, "--version")
	var e *Error
	if !errors.As(err, &e) || e.Code != -1 {
		t.Errorf("Run: got %v, want code -1", err)
	}
	_, err = Pipeline(".", []string{"--version"}, []string{"--version"})
	if !errors.As(err, &e) || e.Code != -1 {
		t.Errorf("Pipeline: got %v, want code -1", err)
	}
}
