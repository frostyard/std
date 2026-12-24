package baseline_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCoverageGateUsesCurrentProfile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("coverage gates require a Unix shell")
	}
	makeBin, err := exec.LookPath("make")
	if err != nil {
		t.Skip("make is not installed")
	}
	r := loadRepo(t)
	for _, tc := range []struct {
		name, goal, producer, want string
		stale, redirected, pass    bool
	}{
		{name: "redirected_check", goal: "check", stale: true, redirected: true, want: "total coverage 0.0% is below the required floor of 95.0%"},
		{name: "redirected_ci", goal: "ci", stale: true, redirected: true, want: "total coverage 0.0% is below the required floor of 95.0%"},
		{name: "parallel_check", goal: "check", producer: "delay", pass: true, want: "check-coverage: observed total statement coverage 100.0% (required >= 95.0%)"},
		{name: "missing_check", goal: "check", producer: "missing", stale: true, want: "go test did not write a nonempty coverage.out"},
		{name: "missing_ci", goal: "ci", producer: "missing", stale: true, want: "go test did not write a nonempty coverage.out"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := coverageGateFixture(t, r)
			if tc.stale {
				writeCoverageFixture(t, dir, "coverage.out", "mode: atomic\ngithub.com/frostyard/std/reporter/fixture.go:3.20,3.32 1 1\n", 0o644)
			}
			args := []string{"GO=./fixture-go", tc.goal}
			if tc.producer == "delay" {
				args = append([]string{"-j8"}, args...)
			}
			goFlags := ""
			if tc.redirected {
				goFlags = "-outputdir=" + t.TempDir()
			}
			cmd := exec.CommandContext(t.Context(), makeBin, args...)
			cmd.Dir = dir
			cmd.Env = append(cmd.Environ(),
				"MAKEFLAGS=", "MFLAGS=", "GNUMAKEFLAGS=", "MAKEFILES=",
				"GOENV=off", "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off", "GOFLAGS="+goFlags,
				"COVERAGE_FIXTURE_PRODUCER="+tc.producer,
			)
			out, err := cmd.CombinedOutput()
			if (err == nil) != tc.pass || !strings.Contains(string(out), tc.want) {
				t.Errorf("make %s: error = %v, want success = %v and output containing %q\n%s", strings.Join(args, " "), err, tc.pass, tc.want, out)
			}
			if tc.producer == "missing" && strings.Contains(string(out), "check-coverage:") {
				t.Errorf("coverage grader ran without a current profile:\n%s", out)
			}
		})
	}
}

func coverageGateFixture(t *testing.T, r *repo) string {
	t.Helper()
	dir := t.TempDir()
	// Keep the real coverage producer and grader; replace only unrelated
	// recipes so the fixture needs neither tool installs nor network access.
	writeCoverageFixture(t, dir, "Makefile", r.read(t, "Makefile")+`
fmt lint vet verify corrections-check corrections-base docs-check test-coverage-check rust-check: ; @:
`, 0o644)
	writeCoverageFixture(t, dir, "go.mod", r.read(t, "go.mod"), 0o644)
	writeCoverageFixture(t, dir, "scripts/check-coverage.sh", r.read(t, "scripts/check-coverage.sh"), 0o755)
	writeCoverageFixture(t, dir, "scripts/example-dirs.sh", "#!/bin/sh\nexit 0\n", 0o755)
	writeCoverageFixture(t, dir, "fixture-go", `#!/bin/sh
case "$COVERAGE_FIXTURE_PRODUCER" in
    delay) sleep 1 ;;
    missing) exit 0 ;;
esac
exec go "$@"
`, 0o755)
	writeCoverageFixture(t, dir, "reporter/fixture.go", "package reporter\n\nfunc fixture() int { return 1 }\n", 0o644)
	writeCoverageFixture(t, dir, "reporter/fixture_test.go", `package reporter

import (
    "os"
    "testing"
)

func TestFixture(t *testing.T) {
    if os.Getenv("COVERAGE_FIXTURE_PRODUCER") == "delay" && fixture() != 1 {
        t.Fatal("unexpected return")
    }
}
`, 0o644)
	return dir
}

func writeCoverageFixture(t *testing.T, dir, name, content string, mode os.FileMode) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}
