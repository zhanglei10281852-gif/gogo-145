// Command batten compiles a theatre flying cue script into the timed step table
// a stage machinery controller runs, and checks it against the machinery's
// limits before anybody stands under a moving bar.
package main

import (
	"os"

	"batten/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
