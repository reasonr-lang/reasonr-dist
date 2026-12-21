package e2e

// The adapters of the standard reasonrd.
import (
	_ "github.com/reasonr-lang/reasonr-mongodb/src"
	_ "github.com/reasonr-lang/reasonr-postgres/src"
	_ "github.com/reasonr-lang/reasonr-stateless/src"
	_ "github.com/reasonr-lang/reasonr-vault/src"
)
