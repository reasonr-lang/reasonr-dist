package web_test

import (
	"os/exec"
	"strings"
	"testing"
)

// makeN is the recipe make would run for target, not running it.
func makeN(t *testing.T, args ...string) string {
	t.Helper()
	cmd := exec.Command("make", append([]string{"-n", "-C", "../.."}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("make -n %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// TestUIInstallsTheCompilersPackages: the platform UI test installs the
// framework's npm packages of the compiler's version, not only the lock's
// (the last release's): 0.8.1's compiler generated types its lock's
// runtime did not export yet (SectionFrame), found in the acceptance stage.
func TestUIInstallsTheCompilersPackages(t *testing.T) {
	out := makeN(t, "ui")
	for _, p := range []string{"@reasonr/runtime@", "@reasonr/std-ui@", "@reasonr/vite@"} {
		if !strings.Contains(out, p) {
			t.Errorf("make ui does not install %s<the compiler's version>:\n%s", p, out)
		}
	}
	if !strings.Contains(out, "github.com/reasonr-lang/reasonr-compiler") {
		t.Errorf("make ui does not take the version of the compiler module:\n%s", out)
	}
}

// TestLinuxBuildsWithoutTheModuleIndex: the linux builds' caches outlive a
// candidate, and Go indexes a module's files there by its version alone; a
// later candidate of the same version must build its own files (0.8.1).
func TestLinuxBuildsWithoutTheModuleIndex(t *testing.T) {
	out := makeN(t, "artifacts", "REASONR_ARTIFACTS=/nowhere", "VERSION=0.0.0")
	if !strings.Contains(out, "docker run") || !strings.Contains(out, "GODEBUG=goindex=0") {
		t.Errorf("the linux builds run with the module index:\n%s", out)
	}
}
