package e2e

import (
	"fmt"
	"os"
	"testing"

	"github.com/reasonr-lang/reasonr-engine/port/flags"
)

// TestMain applies REASONR_FLAGS as reasonrd does: make test-flags runs the
// tests once more for each framework flag set the other way (compiler plan
// 0056, F1).
func TestMain(m *testing.M) {
	unknown, err := flags.FromEnv()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if len(unknown) > 0 {
		fmt.Fprintf(os.Stderr, "%s: no flags %v in this build\n", flags.Env, unknown)
		os.Exit(2)
	}
	os.Exit(m.Run())
}
