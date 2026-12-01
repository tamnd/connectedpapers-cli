package cli

import (
	"github.com/spf13/cobra"
)

func (a *App) edgesCmd() *cobra.Command {
	var minSim float64

	cmd := &cobra.Command{
		Use:   "edges <id>",
		Short: "List pairwise similarity edges from the Connected Papers graph",
		Long: `Return the pairwise similarity edges from the Connected Papers graph for a paper.
Output is one edge per line, suitable for graph analysis tools.

Examples:
  cp edges 204e3073870fae3d05bcbc2f6a8e263d9b72e776
  cp edges arxiv:1706.03762 --min-similarity 0.6 -f jsonl
  cp edges arxiv:1706.03762 -f csv > edges.csv`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := args[0]
			n := a.effectiveLimit(0)
			a.progressf("fetching graph edges for %q...", id)
			edges, err := a.client.Edges(cmd.Context(), id, n, minSim)
			if err != nil {
				return mapFetchErr(err)
			}
			return a.renderOrEmpty(edges, len(edges))
		},
	}

	cmd.Flags().Float64Var(&minSim, "min-similarity", 0, "minimum edge similarity to include (0.0-1.0)")
	return cmd
}
