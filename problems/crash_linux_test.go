package problems

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"testing"
	"time"
)

const testApp = "org.frostyard.nsl"

// resetCrash ends the crash output of the test process after the test.
func resetCrash(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		crash.mu.Lock()
		defer crash.mu.Unlock()
		if crash.f != nil {
			_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
			_ = crash.f.Close()
			crash.f = nil
		}
	})
}

// clearStateEnv sets the state folder variables for 1 test.
func clearStateEnv(t *testing.T) {
	t.Helper()
	t.Setenv("STATE_DIRECTORY", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("HOME", "")
}

func crashFiles(t *testing.T, dir string) []string {
	t.Helper()
	m, err := filepath.Glob(filepath.Join(dir, "*.crash"))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCrashDir(t *testing.T) {
	clearStateEnv(t)
	if _, err := crashDir(testApp); err == nil {
		t.Error("crashDir with no variables: want an error")
	}
	t.Setenv("HOME", "relative")
	if _, err := crashDir(testApp); err == nil {
		t.Error("crashDir with a relative HOME: want an error")
	}
	t.Setenv("HOME", "/home/u")
	check := func(want string) {
		t.Helper()
		got, err := crashDir(testApp)
		if err != nil || got != want {
			t.Errorf("crashDir = %q, %v; want %q", got, err, want)
		}
	}
	check("/home/u/.local/state/frostyard-problems/" + testApp)
	t.Setenv("XDG_STATE_HOME", "/xdg")
	check("/xdg/frostyard-problems/" + testApp)
	t.Setenv("STATE_DIRECTORY", "relative")
	check("/xdg/frostyard-problems/" + testApp)
	t.Setenv("STATE_DIRECTORY", "/var/lib/a:/var/lib/b")
	check("/var/lib/a/frostyard-problems/" + testApp)
	t.Setenv("STATE_DIRECTORY", "/var/lib/a")
	check("/var/lib/a/frostyard-problems/" + testApp)
}

func TestProcessLeftovers(t *testing.T) {
	sock, c := listen(t)
	resetRate(t)
	dir := t.TempDir()
	r := New(testApp, "2.0.0", ComponentCLI, WithSocket(sock))

	writeFile(t, filepath.Join(dir, "a.crash"), crashFixturePanic)
	writeFile(t, filepath.Join(dir, "b.crash"), crashFixtureRepanic)
	writeFile(t, filepath.Join(dir, "c.crash"), strings.TrimPrefix(crashFixturePanic, crashFixtureHeader))
	writeFile(t, filepath.Join(dir, "d.crash"), crashFixtureHeader)
	writeFile(t, filepath.Join(dir, "e.crash"), strings.Replace(crashFixturePanic, testApp, "org.example.app", 1))
	writeFile(t, filepath.Join(dir, "keep.txt"), crashFixturePanic)

	// A file that a live process holds locked (another open file
	// description) is skipped.
	locked := filepath.Join(dir, "f.crash")
	writeFile(t, locked, crashFixturePanic)
	lf, err := os.Open(locked)
	if err != nil {
		t.Fatal(err)
	}
	defer lf.Close()
	if err := syscall.Flock(int(lf.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}

	// A symlink is not followed, and stays.
	if err := os.Symlink(filepath.Join(dir, "keep.txt"), filepath.Join(dir, "g.crash")); err != nil {
		t.Fatal(err)
	}
	// A folder that cannot be read is removed with no record.
	if err := os.Mkdir(filepath.Join(dir, "h.crash"), 0o700); err != nil {
		t.Fatal(err)
	}

	r.processLeftovers(dir)

	rec := readRecord(t, c)
	if rec["FROSTYARD_APP_VERSION"] != "1.2.3" || rec["FROSTYARD_COMPONENT"] != "daemon" || rec["MESSAGE"] != "panic: boom" {
		t.Errorf("record = %q, want the identity of the crash file header", rec)
	}
	if _, err := Validate(rec); err != nil {
		t.Errorf("Validate = %v", err)
	}
	checkFrames(t, strings.Split(rec["FROSTYARD_FRAMES"], "\n"))
	expectNone(t, c)

	got := crashFiles(t, dir)
	want := []string{locked, filepath.Join(dir, "g.crash")}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("crash files left = %q, want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "keep.txt")); err != nil {
		t.Errorf("keep.txt: %v", err)
	}
}

func TestProcessLeftoversLimit(t *testing.T) {
	sock, c := listen(t)
	resetRate(t)
	dir := t.TempDir()
	for i := range 10 {
		writeFile(t, filepath.Join(dir, fmt.Sprintf("%02d.crash", i)), crashFixtureHeader)
	}
	New(testApp, "1.0.0", ComponentCLI, WithSocket(sock)).processLeftovers(dir)
	if got := len(crashFiles(t, dir)); got != 10-crashMaxPerStart {
		t.Errorf("%d files left, want %d", got, 10-crashMaxPerStart)
	}
	expectNone(t, c)
}

func TestCrashOutputInProcess(t *testing.T) {
	sock, c := listen(t)
	resetRate(t)
	resetCrash(t)
	clearStateEnv(t)
	state := t.TempDir()
	t.Setenv("STATE_DIRECTORY", state)
	dir := filepath.Join(state, "frostyard-problems", testApp)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "old.crash"), crashFixtureFatal)

	r := New(testApp, "1.4.0", ComponentGUI, WithSocket(sock))
	if err := r.CrashOutput(); err != nil {
		t.Fatalf("CrashOutput = %v", err)
	}
	if rec := readRecord(t, c); rec["MESSAGE"] != "fatal error: concurrent map writes" {
		t.Errorf("record = %q", rec)
	}
	expectNone(t, c)

	files := crashFiles(t, dir)
	if len(files) != 1 {
		t.Fatalf("crash files = %q, want 1 own file", files)
	}
	fi, err := os.Stat(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("crash file mode = %v, want 0600", fi.Mode().Perm())
	}
	data, _ := os.ReadFile(files[0])
	if string(data) != crashHeader(testApp, "1.4.0", ComponentGUI) {
		t.Errorf("crash file = %q", data)
	}

	// The own file is locked: a leftover scan skips it.
	r.processLeftovers(dir)
	if len(crashFiles(t, dir)) != 1 {
		t.Error("the own crash file was removed")
	}
	// A second call does nothing.
	if err := r.CrashOutput(); err != nil {
		t.Errorf("second CrashOutput = %v", err)
	}
	if len(crashFiles(t, dir)) != 1 {
		t.Error("a second call made a second crash file")
	}

	// RecoverPanic marks the own file after it records.
	func() {
		defer func() { _ = recover() }()
		defer r.RecoverPanic()
		panic("marked")
	}()
	readRecord(t, c)
	data, _ = os.ReadFile(files[0])
	if !strings.HasSuffix(string(data), recordedMarker+"\n") {
		t.Errorf("crash file = %q, want the recorded marker", data)
	}
}

func TestCrashOutputBracketedStateDirectory(t *testing.T) {
	sock, c := listen(t)
	resetRate(t)
	resetCrash(t)
	state := filepath.Join(t.TempDir(), "app [work]")
	t.Setenv("STATE_DIRECTORY", state)
	dir := filepath.Join(state, "frostyard-problems", testApp)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(dir, "old.crash")
	writeFile(t, old, crashFixturePanic)

	r := New(testApp, "2.0.0", ComponentCLI, WithSocket(sock))
	if err := r.CrashOutput(); err != nil {
		t.Fatalf("CrashOutput = %v", err)
	}
	rec := readRecord(t, c)
	if rec["MESSAGE"] != "panic: boom" || rec["FROSTYARD_APP_VERSION"] != "1.2.3" {
		t.Errorf("record = %q, want the leftover panic and version", rec)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Errorf("processed crash file should be gone, stat error = %v", err)
	}
}

func TestCrashOutputErrors(t *testing.T) {
	resetCrash(t)
	clearStateEnv(t)
	r := New(testApp, "1.0.0", ComponentCLI, WithSocket(filepath.Join(t.TempDir(), "none")))
	if err := r.CrashOutput(); err == nil {
		t.Error("CrashOutput with no state folder: want an error")
	}

	file := filepath.Join(t.TempDir(), "file")
	writeFile(t, file, "")
	t.Setenv("STATE_DIRECTORY", file)
	if err := r.CrashOutput(); err == nil {
		t.Error("CrashOutput with a file as state folder: want an error")
	}

	if os.Getuid() == 0 {
		t.Skip("root can write to a read-only folder")
	}
	state := t.TempDir()
	dir := filepath.Join(state, "frostyard-problems", testApp)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	t.Setenv("STATE_DIRECTORY", state)
	if err := r.CrashOutput(); err == nil {
		t.Error("CrashOutput with a read-only folder: want an error")
	}
	crash.mu.Lock()
	active := crash.f != nil
	crash.mu.Unlock()
	if active {
		t.Error("crash output is active after an error")
	}
}

func TestCloseRemove(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "*.crash")
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Errorf("x")
	if err := closeRemove(f, want); err != want {
		t.Errorf("closeRemove = %v, want %v", err, want)
	}
	if _, err := os.Stat(f.Name()); !os.IsNotExist(err) {
		t.Errorf("file still there: %v", err)
	}
}

func TestCrashSubprocess(t *testing.T) {
	state := t.TempDir()
	dir := filepath.Join(state, "frostyard-problems", testApp)
	env := []string{"STATE_DIRECTORY=" + state, "PROBLEMS_TEST_SOCKET=" + filepath.Join(state, "none")}

	code, stderr := runHelper(t, "crash", env...)
	if code != 2 {
		t.Fatalf("exit code = %d, want 2; stderr:\n%s", code, stderr)
	}
	if !strings.Contains(stderr, "crash boom") || !strings.Contains(stderr, "crashingGoroutine") {
		t.Errorf("stderr:\n%s", stderr)
	}
	files := crashFiles(t, dir)
	if len(files) != 1 {
		t.Fatalf("crash files = %q, want 1", files)
	}
	data, _ := os.ReadFile(files[0])
	if !strings.HasPrefix(string(data), crashHeader(testApp, "1.2.3", ComponentCLI)+"panic: crash boom") {
		t.Errorf("crash file = %q", data)
	}

	// The next start turns the file into 1 record, with the version of the
	// run that crashed.
	sock, c := listen(t)
	code, stderr = runHelper(t, "leftover", "STATE_DIRECTORY="+state, "PROBLEMS_TEST_SOCKET="+sock, "PROBLEMS_TEST_VERSION=1.3.0")
	if code != 0 {
		t.Fatalf("leftover run: exit code = %d; stderr:\n%s", code, stderr)
	}
	rec := readRecord(t, c)
	if rec["FROSTYARD_APP_VERSION"] != "1.2.3" || rec["MESSAGE"] != "panic: crash boom" || rec["FROSTYARD_CLASS"] != "panic" {
		t.Errorf("record = %q", rec)
	}
	frames := strings.Split(rec["FROSTYARD_FRAMES"], "\n")
	checkFrames(t, frames)
	if !containsFrame(frames, "github.com/frostyard/std/problems.crashingGoroutine") {
		t.Errorf("frames %q do not hold crashingGoroutine", frames)
	}
	if _, err := Validate(rec); err != nil {
		t.Errorf("Validate = %v", err)
	}
	expectNone(t, c)
	if _, err := os.Stat(files[0]); !os.IsNotExist(err) {
		t.Errorf("the leftover file is still there: %v", err)
	}
}

func TestRecoverPanicCrashOutputSubprocess(t *testing.T) {
	state := t.TempDir()
	dir := filepath.Join(state, "frostyard-problems", testApp)
	sock, c := listen(t)
	env := []string{"STATE_DIRECTORY=" + state, "PROBLEMS_TEST_SOCKET=" + sock}

	code, stderr := runHelper(t, "recover-crash", env...)
	if code != 2 {
		t.Fatalf("exit code = %d, want 2; stderr:\n%s", code, stderr)
	}
	readRecord(t, c)
	files := crashFiles(t, dir)
	if len(files) != 1 {
		t.Fatalf("crash files = %q, want 1", files)
	}
	data, _ := os.ReadFile(files[0])
	if !strings.Contains(string(data), recordedMarker+"\n") || !strings.Contains(string(data), "[recovered, repanicked]") {
		t.Errorf("crash file = %q, want the marker and the re-panic", data)
	}

	// The next start makes no second record.
	if code, stderr := runHelper(t, "leftover", env...); code != 0 {
		t.Fatalf("leftover run: exit code = %d; stderr:\n%s", code, stderr)
	}
	expectNone(t, c)
}

func TestRecoverPanicReplayedAfterSendFailure(t *testing.T) {
	state := "STATE_DIRECTORY=" + t.TempDir()
	missing := "PROBLEMS_TEST_SOCKET=" + filepath.Join(t.TempDir(), "j")
	if code, stderr := runHelper(t, "recover-crash", state, missing); code != 2 {
		t.Fatalf("crash run: exit code = %d, want 2; stderr:\n%s", code, stderr)
	}

	// A panic that could not be recorded at crash time is reported at the next start.
	sock, c := listen(t)
	if code, stderr := runHelper(t, "leftover", state, "PROBLEMS_TEST_SOCKET="+sock); code != 0 {
		t.Fatalf("leftover run: exit code = %d; stderr:\n%s", code, stderr)
	}
	if rec := readRecord(t, c); rec["FROSTYARD_CLASS"] != "panic" || rec["MESSAGE"] != "panic: helper boom [recovered, repanicked]" {
		t.Errorf("record = %q, want the leftover panic", rec)
	}
	expectNone(t, c)
}

// TestCrashOutputCreateWindow runs a leftover scan of a concurrent start in
// the window after the own crash file is created and before it is locked.
// The scan must not remove the file of the live process.
func TestCrashOutputCreateWindow(t *testing.T) {
	sock, c := listen(t)
	resetRate(t)
	resetCrash(t)
	clearStateEnv(t)
	state := t.TempDir()
	t.Setenv("STATE_DIRECTORY", state)
	dir := filepath.Join(state, "frostyard-problems", testApp)
	scans := 0
	testAfterCreate = func(string) {
		scans++
		New(testApp, "1.0.0", ComponentCLI, WithSocket(sock)).processLeftovers(dir)
	}
	t.Cleanup(func() { testAfterCreate = nil })

	if err := New(testApp, "1.0.0", ComponentCLI, WithSocket(sock)).CrashOutput(); err != nil {
		t.Fatalf("CrashOutput = %v", err)
	}
	if scans == 0 {
		t.Fatal("the hook did not run")
	}
	files := crashFiles(t, dir)
	if len(files) != 1 {
		t.Fatalf("crash files = %q, want the own file", files)
	}
	crash.mu.Lock()
	own, err := crash.f.Stat()
	crash.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	published, err := os.Stat(files[0])
	if err != nil || !os.SameFile(own, published) {
		t.Errorf("the published file %s is not the crash output file (%v)", files[0], err)
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "*.crash-new")); len(m) != 0 {
		t.Errorf("temporary files left: %q", m)
	}
	expectNone(t, c)
}

// TestStaleCrashNew checks that a *.crash-new file of a dead process is
// removed with no record, and that a fresh or locked one stays.
func TestStaleCrashNew(t *testing.T) {
	sock, c := listen(t)
	resetRate(t)
	dir := t.TempDir()
	old := time.Now().Add(-2 * time.Hour)

	stale := filepath.Join(dir, "1.crash-new")
	writeFile(t, stale, crashFixturePanic)
	fresh := filepath.Join(dir, "2.crash-new")
	writeFile(t, fresh, crashFixturePanic)
	locked := filepath.Join(dir, "3.crash-new")
	writeFile(t, locked, crashFixturePanic)
	for _, p := range []string{stale, locked} {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	lf, err := os.Open(locked)
	if err != nil {
		t.Fatal(err)
	}
	defer lf.Close()
	if err := syscall.Flock(int(lf.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}

	New(testApp, "1.0.0", ComponentCLI, WithSocket(sock)).processLeftovers(dir)

	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("the stale .crash-new file is still there: %v", err)
	}
	for _, p := range []string{fresh, locked} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s was removed: %v", p, err)
		}
	}
	expectNone(t, c) // a .crash-new file is never parsed
}

// lockFile holds an exclusive flock on path until the test ends, as a live
// process holds its own crash file.
func lockFile(t *testing.T, path string) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
}

// leftNames returns the base names of the files in dir that match pattern.
func leftNames(t *testing.T, dir, pattern string) string {
	t.Helper()
	m, err := filepath.Glob(filepath.Join(dir, pattern))
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(m))
	for i, p := range m {
		names[i] = filepath.Base(p)
	}
	return strings.Join(names, ",")
}

// TestProcessLeftoversLimitOrder checks that the leftover scan takes the
// crash files in name order, that a locked file is skipped and does not
// count toward the cap, and that it stops after crashMaxPerStart files.
func TestProcessLeftoversLimitOrder(t *testing.T) {
	sock, c := listen(t)
	resetRate(t)
	dir := t.TempDir()
	for i := range 11 {
		writeFile(t, filepath.Join(dir, fmt.Sprintf("%02d.crash", i)), crashFixtureHeader)
	}
	lockFile(t, filepath.Join(dir, "03.crash"))

	New(testApp, "1.0.0", ComponentCLI, WithSocket(sock)).processLeftovers(dir)

	if got, want := leftNames(t, dir, "*.crash"), "03.crash,09.crash,10.crash"; got != want {
		t.Errorf("crash files left = %q, want %q", got, want)
	}
	expectNone(t, c)
}

// TestStaleCrashNewLimitOrder checks that the stale *.crash-new scan takes
// the files in name order, that a locked or fresh file is kept and does not
// count toward the cap, and that it stops after crashMaxPerStart removals.
func TestStaleCrashNewLimitOrder(t *testing.T) {
	sock, c := listen(t)
	resetRate(t)
	dir := t.TempDir()
	old := time.Now().Add(-2 * time.Hour)
	for i := range 12 {
		p := filepath.Join(dir, fmt.Sprintf("%02d.crash-new", i))
		writeFile(t, p, crashFixturePanic)
		if i == 5 {
			continue // fresh: a live process that has not locked it yet
		}
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	lockFile(t, filepath.Join(dir, "02.crash-new"))

	New(testApp, "1.0.0", ComponentCLI, WithSocket(sock)).processLeftovers(dir)

	want := "02.crash-new,05.crash-new,10.crash-new,11.crash-new"
	if got := leftNames(t, dir, "*.crash-new"); got != want {
		t.Errorf(".crash-new files left = %q, want %q", got, want)
	}
	expectNone(t, c) // a .crash-new file is never parsed
}

// TestProcessLeftoversBothCaps checks that the *.crash-new scan runs, with a
// cap of its own, also after the *.crash scan reached its cap.
func TestProcessLeftoversBothCaps(t *testing.T) {
	sock, c := listen(t)
	resetRate(t)
	dir := t.TempDir()
	old := time.Now().Add(-2 * time.Hour)
	for i := range 10 {
		writeFile(t, filepath.Join(dir, fmt.Sprintf("%02d.crash", i)), crashFixtureHeader)
		p := filepath.Join(dir, fmt.Sprintf("%02d.crash-new", i))
		writeFile(t, p, crashFixturePanic)
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}

	New(testApp, "1.0.0", ComponentCLI, WithSocket(sock)).processLeftovers(dir)

	if got, want := leftNames(t, dir, "*.crash"), "08.crash,09.crash"; got != want {
		t.Errorf("crash files left = %q, want %q", got, want)
	}
	if got, want := leftNames(t, dir, "*.crash-new"), "08.crash-new,09.crash-new"; got != want {
		t.Errorf(".crash-new files left = %q, want %q", got, want)
	}
	expectNone(t, c)
}

// TestRecoverPanicMultilineSubprocess: a recorded panic with a multi-line
// value gives no second record from its crash file.
func TestRecoverPanicMultilineSubprocess(t *testing.T) {
	state := t.TempDir()
	dir := filepath.Join(state, "frostyard-problems", testApp)
	sock, c := listen(t)
	env := []string{"STATE_DIRECTORY=" + state, "PROBLEMS_TEST_SOCKET=" + sock}

	code, stderr := runHelper(t, "recover-crash-multiline", env...)
	if code != 2 {
		t.Fatalf("exit code = %d, want 2; stderr:\n%s", code, stderr)
	}
	if !strings.Contains(stderr, "panic: first\n\tsecond [recovered, repanicked]\n") {
		t.Errorf("stderr does not hold the Go runtime's multi-line re-panic:\n%s", stderr)
	}
	if rec := readRecord(t, c); rec["MESSAGE"] != "first\nsecond" {
		t.Errorf("MESSAGE = %q", rec["MESSAGE"])
	}
	files := crashFiles(t, dir)
	if len(files) != 1 {
		t.Fatalf("crash files = %q, want 1", files)
	}
	data, _ := os.ReadFile(files[0])
	if !strings.Contains(string(data), recordedMarker+"\n") || !strings.Contains(string(data), "\tsecond [recovered, repanicked]\n") {
		t.Errorf("crash file = %q", data)
	}

	if code, stderr := runHelper(t, "leftover", env...); code != 0 {
		t.Fatalf("leftover run: exit code = %d; stderr:\n%s", code, stderr)
	}
	expectNone(t, c)
}

// TestCreateCrashFileName covers a name that is taken at publish time, and a
// temporary file that disappears.
func TestCreateCrashFileName(t *testing.T) {
	dir := t.TempDir()
	r := New(testApp, "1.0.0", ComponentCLI)
	t.Cleanup(func() { testAfterCreate = nil })

	// The first name is taken once: the next try gets a new name.
	taken := 0
	testAfterCreate = func(tmp string) {
		if taken == 0 {
			writeFile(t, strings.TrimSuffix(tmp, crashNewSuffix)+crashSuffix, "")
		}
		taken++
	}
	f, err := r.createCrashFile(dir)
	if err != nil {
		t.Fatalf("createCrashFile = %v", err)
	}
	f.Close()
	if taken != 2 {
		t.Errorf("tries = %d, want 2", taken)
	}

	// Every name is taken.
	testAfterCreate = func(tmp string) {
		writeFile(t, strings.TrimSuffix(tmp, crashNewSuffix)+crashSuffix, "")
	}
	if _, err := r.createCrashFile(dir); err == nil {
		t.Error("createCrashFile with every name taken: want an error")
	}

	// The temporary file disappears before it is published.
	testAfterCreate = func(tmp string) { _ = os.Remove(tmp) }
	if _, err := r.createCrashFile(dir); err == nil {
		t.Error("createCrashFile with a removed temporary file: want an error")
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "*"+crashNewSuffix)); len(m) != 0 {
		t.Errorf("temporary files left: %q", m)
	}
}

// TestNestedPanicAfterRecordedSubprocess: an earlier recorded panic left
// the marker; a later crash with a nested re-panic chain must still give 1
// record at the next start.
func TestNestedPanicAfterRecordedSubprocess(t *testing.T) {
	state := t.TempDir()
	dir := filepath.Join(state, "frostyard-problems", testApp)
	sock, c := listen(t)
	env := []string{"STATE_DIRECTORY=" + state, "PROBLEMS_TEST_SOCKET=" + sock}

	code, stderr := runHelper(t, "nested-after-recorded", env...)
	if code != 2 {
		t.Fatalf("exit code = %d, want 2; stderr:\n%s", code, stderr)
	}
	const chain = "panic: later failure\n\tpanic: cleanup failure [recovered, repanicked]\n"
	if !strings.HasPrefix(stderr, chain) {
		t.Errorf("stderr does not start with the Go runtime's nested panic chain:\n%s", stderr)
	}
	if rec := readRecord(t, c); rec["MESSAGE"] != "first failure" {
		t.Errorf("record of panic 1: MESSAGE = %q", rec["MESSAGE"])
	}
	expectNone(t, c)
	files := crashFiles(t, dir)
	if len(files) != 1 {
		t.Fatalf("crash files = %q, want 1", files)
	}
	data, _ := os.ReadFile(files[0])
	if !strings.Contains(string(data), recordedMarker+"\n") || !strings.Contains(string(data), chain) {
		t.Errorf("crash file = %q, want the marker and the chain", data)
	}

	if code, stderr := runHelper(t, "leftover", env...); code != 0 {
		t.Fatalf("leftover run: exit code = %d; stderr:\n%s", code, stderr)
	}
	rec := readRecord(t, c)
	if want := "panic: later failure\npanic: cleanup failure [recovered, repanicked]"; rec["MESSAGE"] != want {
		t.Errorf("MESSAGE = %q, want %q", rec["MESSAGE"], want)
	}
	frames := strings.Split(rec["FROSTYARD_FRAMES"], "\n")
	checkFrames(t, frames)
	found := false
	for _, f := range frames {
		if strings.HasPrefix(f, "github.com/frostyard/std/problems.laterFailure") {
			found = true
		}
	}
	if !found {
		t.Errorf("frames %q do not hold laterFailure", frames)
	}
	expectNone(t, c)
}
