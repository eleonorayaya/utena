package norex_test

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestHelperCallsRex only does anything when re-run by
// TestRun_FailsWhenATestRunsRex.
func TestHelperCallsRex(t *testing.T) {
	if os.Getenv("NOREX_HELPER") != "1" {
		return
	}
	_ = exec.Command("rex", "norex-helper-probe").Run()
}

func TestRun_FailsWhenATestRunsRex(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperCallsRex$")
	cmd.Env = append(os.Environ(), "NOREX_HELPER=1")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("the run passed although a test ran rex:\n%s", out)
	}
	if !strings.Contains(string(out), "norex-helper-probe") {
		t.Fatalf("the output does not name the call:\n%s", out)
	}
}

func TestRun_PassesWhenNothingRunsRex(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperCallsRex$")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the helper without its flag should pass: %v\n%s", err, out)
	}
}

func TestRun_SetsUpAnIsolatedEnvironment(t *testing.T) {
	path, err := exec.LookPath("rex")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(path, "utena-norex-") {
		t.Fatalf("rex resolves to %s, not the stub", path)
	}
	if got := os.Getenv("REX_SERVER"); !strings.Contains(got, "nonexistent") {
		t.Fatalf("REX_SERVER = %q", got)
	}
	if got := os.Getenv("HOME"); !strings.Contains(got, "utena-norex-") {
		t.Fatalf("HOME = %q", got)
	}
	if _, ok := os.LookupEnv("REX_BLOCK"); ok {
		t.Fatal("REX_BLOCK is still set")
	}
}
