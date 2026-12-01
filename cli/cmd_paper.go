package cli

import (
	"github.com/spf13/cobra"
)

func (a *App) paperCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "paper <id>",
		Short: "Fetch a single paper by Semantic Scholar ID, arXiv ID, or DOI",
		Long: `Fetch a single paper record.

Accepted ID formats:
  - Semantic Scholar paper ID (40-char hex)
  - arxiv:1706.03762
  - doi:10.18653/v1/2020.acl-main.703

Examples:
  cp paper 204e3073870fae3d05bcbc2f6a8e263d9b72e776
  cp paper arxiv:1706.03762
  cp paper doi:10.18653/v1/2020.acl-main.703 -f json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := args[0]
			a.progressf("fetching paper %q...", id)
			p, err := a.client.Paper(cmd.Context(), id)
			if err != nil {
				return mapFetchErr(err)
			}
			return a.render(p)
		},
	}
	return cmd
}
