//go:build unix

package baseline_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestBump runs the actual recipe in a temporary directory without a Git repo.
// MAKE=true bypasses the nested check; the stubs never call the real tools.
func TestBump(t *testing.T) {
	makePath, err := exec.LookPath("make")
	if err != nil {
		t.Skipf("make is unavailable: %v", err)
	}
	r := loadRepo(t)
	makefile := r.read(t, "Makefile")
	mise := r.read(t, "mise.toml")
	gomod := r.read(t, "go.mod")

	const version = "v0.1.2"
	const status = "<status><--porcelain>\nnext\n"
	const tag = "<tag><-a><" + version + "><-m><Version " + version + ">\n"
	const push = "<push><origin><" + version + ">\n"
	for _, tc := range []struct {
		name, next, svuExit, tagExit, pushExit, calls string
		wantFail                                      bool
	}{
		{"svu fails", "", "41", "0", "0", status, true},
		{"svu prints a version but fails", version, "41", "0", "0", status, true},
		{"svu returns no version", "", "0", "0", "0", status, true},
		{"tag fails", version, "0", "42", "0", status + tag, true},
		{"push fails", version, "0", "0", "43", status + tag + push, true},
		{"push succeeds", version, "0", "0", "0", status + tag + push, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			write := func(name, content string, mode os.FileMode) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), mode); err != nil {
					t.Fatal(err)
				}
			}
			write("Makefile", makefile, 0o600)
			write("mise.toml", mise, 0o600)
			write("go.mod", gomod, 0o600)
			write("svu", `#!/bin/sh
case "$1" in
  --version) echo 'GitVersion: 0.0.0' ;;
  next) echo next >> calls; printf '%s' "$NEXT_VERSION"; exit "$SVU_EXIT" ;;
  *) exit 99 ;;
esac
`, 0o700)
			write("git", `#!/bin/sh
{
  printf '<%s>' "$@"
  printf '\n'
} >> calls
case "$1" in
  status) exit 0 ;;
  tag) exit "$TAG_EXIT" ;;
  push) exit "$PUSH_EXIT" ;;
  *) exit 99 ;;
esac
`, 0o700)

			cmd := exec.CommandContext(t.Context(), makePath, "--no-print-directory", "MAKE=true", "SVU_VERSION=0.0.0", "bump")
			cmd.Dir = dir
			cmd.Env = []string{
				"PATH=" + dir + string(os.PathListSeparator) + os.Getenv("PATH"),
				"NEXT_VERSION=" + tc.next,
				"SVU_EXIT=" + tc.svuExit,
				"TAG_EXIT=" + tc.tagExit,
				"PUSH_EXIT=" + tc.pushExit,
			}
			out, err := cmd.CombinedOutput()
			if (err != nil) != tc.wantFail {
				t.Errorf("make bump: error = %v, want failure = %t\n%s", err, tc.wantFail, out)
			}
			calls, err := os.ReadFile(filepath.Join(dir, "calls"))
			if err != nil {
				t.Fatalf("read stub calls: %v\n%s", err, out)
			}
			if string(calls) != tc.calls {
				t.Errorf("stub calls = %q, want %q", calls, tc.calls)
			}
			if strings.Contains(string(out), "Tagged ") && !strings.HasSuffix(tc.calls, push) {
				t.Errorf("reported a successful tag before stopping: %s", out)
			}
		})
	}
}
