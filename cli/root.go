// Package cli builds the cmu command tree on top of the cmu15445 library.
package cli

import (
	"github.com/spf13/cobra"
)

// Build metadata, set via -ldflags at release time.
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

// Root builds the root command and its subtree.
func Root() *cobra.Command {
	root := &cobra.Command{
		Use:   "cmu",
		Short: "Browse CMU 15-445 Database Systems course content",
		Long: `Browse CMU 15-445 Database Systems course content

This is a fresh scaffold. Add your commands here on top of the cmu15445
library package, then wire them into Root with root.AddCommand.`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	root.AddCommand(newVersionCmd())
	// TODO: root.AddCommand(newGetCmd()), etc.
	return root
}
