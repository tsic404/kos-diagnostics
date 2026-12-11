package diagnostics

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// coverageProfile writes a profile with the first coveredAddr blocks hit, each
// block contributing one statement. The path keeps the gate's own parser and
// ratio maths under test rather than a Go reimplementation of them.
func coverageProfile(t *testing.T, covered, total int) string {
	t.Helper()
	var profile strings.Builder
	profile.WriteString("mode: set\n")
	for line := 1; line <= total; line++ {
		hits := 0
		if line <= covered {
			hits = 1
		}
		fmt.Fprintf(&profile, "example/p.go:%d.1,%d.2 1 %d\n", line, line, hits)
	}
	path := filepath.Join(t.TempDir(), "coverage.out")
	if err := os.WriteFile(path, []byte(profile.String()), 0o644); err != nil {
		t.Fatalf("write coverage profile: %v", err)
	}
	return path
}

// runCoverageGate starts the script by its real entry and returns its exit
// code, including non-zero codes that signal a failed gate or bad input.
func runCoverageGate(t *testing.T, profile, minimum string) (string, int) {
	t.Helper()
	output, err := exec.Command("sh", "scripts/coverage.sh", profile, minimum).CombinedOutput()
	if err == nil {
		return string(output), 0
	}
	exitErr, ok := err.(*exec.ExitError)
	if !ok {
		t.Fatalf("run coverage script: %v", err)
	}
	return string(output), exitErr.ExitCode()
}

func TestCoverageGateMinimum__PassesAtOrBelowFailsAboveAndRejectsFiner(t *testing.T) {
	profile := coverageProfile(t, 80, 100)
	for _, test := range []struct {
		name    string
		minimum string
		code    int
		output  string
	}{
		{
			name:    "minimum at the coverage__passes",
			minimum: "80",
			code:    0,
			output:  "coverage: 80.00% (80/100 statements)",
		},
		{
			name:    "minimum above the coverage__fails",
			minimum: "80.01",
			code:    1,
			output:  "coverage 80.00% is below the 80.01% threshold",
		},
		{
			name:    "minimum below the coverage__passes",
			minimum: "79.99",
			code:    0,
			output:  "coverage: 80.00% (80/100 statements)",
		},
		{
			name:    "minimum finer than the report__rejected",
			minimum: "80.0000000000000000001",
			code:    2,
			output:  "at most two decimals",
		},
		{
			name:    "minimum with three decimals__rejected",
			minimum: "80.001",
			code:    2,
			output:  "at most two decimals",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			output, code := runCoverageGate(t, profile, test.minimum)
			if code != test.code {
				t.Fatalf("exit code = %d, want %d; output:\n%s", code, test.code, output)
			}
			if !strings.Contains(output, test.output) {
				t.Fatalf("output does not contain %q:\n%s", test.output, output)
			}
		})
	}
}
