package cli

import (
	"github.com/spf13/cobra"
	"github.com/tamnd/cmu15445-cli/cmu15445"
)

func (a *App) lecturesCmd() *cobra.Command {
	var semester string

	cmd := &cobra.Command{
		Use:   "lectures",
		Short: "List lectures from the course schedule",
		Long: `List lectures from the CMU 15-445 course schedule page.

By default the fall2024 semester is used. Pass --semester to select
another semester (e.g. fall2023, spring2024).`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if semester == "" {
				semester = cmu15445.DefaultSemester
			}
			n := a.effectiveLimit(0)
			a.progressf("fetching schedule for %s...", semester)
			lectures, err := a.client.Lectures(cmd.Context(), semester, n)
			if err != nil {
				return mapFetchErr(err)
			}
			return a.renderOrEmpty(lectures, len(lectures))
		},
	}

	cmd.Flags().StringVar(&semester, "semester", "", "semester to fetch (default: "+cmu15445.DefaultSemester+")")
	return cmd
}
