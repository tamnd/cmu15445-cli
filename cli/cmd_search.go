package cli

import (
	"github.com/spf13/cobra"
	"github.com/tamnd/cmu15445-cli/cmu15445"
)

func (a *App) searchCmd() *cobra.Command {
	var semester string

	cmd := &cobra.Command{
		Use:   "search <query>",
		Short: "Search lectures by topic",
		Long: `Search the CMU 15-445 lecture schedule for lectures whose topic or
notes contain the given query (case-insensitive substring match).`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if semester == "" {
				semester = cmu15445.DefaultSemester
			}
			query := args[0]
			n := a.effectiveLimit(0)
			a.progressf("searching lectures for %q in %s...", query, semester)
			results, err := a.client.Search(cmd.Context(), query, semester, n)
			if err != nil {
				return mapFetchErr(err)
			}
			return a.renderOrEmpty(results, len(results))
		},
	}

	cmd.Flags().StringVar(&semester, "semester", "", "semester to search (default: "+cmu15445.DefaultSemester+")")
	return cmd
}
