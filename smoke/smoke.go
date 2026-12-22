// Package smoke is the binary plugin of the release check (plan 0024): it
// registers the command plugin-smoke, and make smoke loads it into the
// built reasonrd with --plugin. It also links every plugin of reasonrd: a
// binary plugin is built position independent, and a package the host
// links but a plugin cannot be built with (assembly that breaks under
// dynamic linking) fails the release instead of the plugins built for it.
package smoke

import (
	"context"
	"fmt"
	"io"

	"github.com/reasonr-lang/reasonr-engine/port/registry"

	_ "github.com/reasonr-lang/reasonr-clickhouse/src"
	_ "github.com/reasonr-lang/reasonr-kafka/src"
	_ "github.com/reasonr-lang/reasonr-mongodb/src"
	_ "github.com/reasonr-lang/reasonr-postgres/src"
	_ "github.com/reasonr-lang/reasonr-stateless/src"
	_ "github.com/reasonr-lang/reasonr-vault/src"
	_ "github.com/reasonr-lang/reasonr-web/bundle/src"
	_ "github.com/reasonr-lang/reasonr-web/driver/src"
)

func init() {
	registry.RegisterCommand("plugin-smoke", func(_ context.Context, _ []string, stdout, _ io.Writer) int {
		fmt.Fprintln(stdout, "plugin-smoke: the binary plugin is loaded")
		return 0
	})
}
