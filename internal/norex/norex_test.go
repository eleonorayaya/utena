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

// TestHelperCallsBd only does anything when re-run by
// TestRun_FailsWhenATestRunsBd.
func TestHelperCallsBd(t *testing.T) {
	if os.Getenv("NOREX_HELPER_BD") != "1" {
		return
	}
	_ = exec.Command("bd", "norex-bd-probe").Run()
}

// TestHelperChecksBdEnvironment only does anything when re-run by
// TestRun_UnsetsBeadsVariablesAndSetsDoNotTrack.
func TestHelperChecksBdEnvironment(t *testing.T) {
	if os.Getenv("NOREX_HELPER_ENV") != "1" {
		return
	}
	for _, name := range []string{"BEADS_DIR", "BEADS_ACTOR", "BD_ACTOR", "BEADS_DOLT_SERVER_PORT"} {
		if v, ok := os.LookupEnv(name); ok {
			t.Errorf("%s is still set to %q", name, v)
		}
	}
	if got := os.Getenv("DO_NOT_TRACK"); got != "1" {
		t.Errorf("DO_NOT_TRACK = %q", got)
	}
}

func TestRun_FailsWhenATestRunsBd(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperCallsBd$")
	cmd.Env = append(os.Environ(), "NOREX_HELPER_BD=1")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("the run passed although a test ran bd:\n%s", out)
	}
	if !strings.Contains(string(out), "norex-bd-probe") {
		t.Fatalf("the output does not name the call:\n%s", out)
	}
}

func TestRun_UnsetsBeadsVariablesAndSetsDoNotTrack(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperChecksBdEnvironment$")
	cmd.Env = append(os.Environ(), "NOREX_HELPER_ENV=1", "BEADS_DIR=/x", "BEADS_ACTOR=a", "BD_ACTOR=b", "BEADS_DOLT_SERVER_PORT=3308", "DO_NOT_TRACK=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the environment was not cleaned: %v\n%s", err, out)
	}
}

func TestRun_PutsABdStubFirstOnPath(t *testing.T) {
	path, err := exec.LookPath("bd")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(path, "utena-norex-") {
		t.Fatalf("bd resolves to %s, not the stub", path)
	}
}
