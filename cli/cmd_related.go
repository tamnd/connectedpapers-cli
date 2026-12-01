package cli

import (
	"github.com/spf13/cobra"
)

func (a *App) relatedCmd() *cobra.Command {
	var minSim float64

	cmd := &cobra.Command{
		Use:   "related <id>",
		Short: "Find papers related to a given paper via the Connected Papers graph",
		Long: `Fetch the Connected Papers similarity graph for a paper and return the related
papers, ranked by similarity score. The id can be a Semantic Scholar paper ID,
arXiv ID (arxiv:...), or DOI (doi:...).

Examples:
  cp related 204e3073870fae3d05bcbc2f6a8e263d9b72e776
  cp related arxiv:1706.03762 --limit 20
  cp related doi:10.18653/v1/2020.acl-main.703 --min-similarity 0.5 -f json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := args[0]
			n := a.effectiveLimit(10)
			a.progressf("fetching related papers for %q...", id)
			nodes, err := a.client.Related(cmd.Context(), id, n, minSim)
			if err != nil {
				return mapFetchErr(err)
			}
			return a.renderOrEmpty(nodes, len(nodes))
		},
	}

	cmd.Flags().Float64Var(&minSim, "min-similarity", 0, "minimum similarity threshold (0.0-1.0)")
	return cmd
}
