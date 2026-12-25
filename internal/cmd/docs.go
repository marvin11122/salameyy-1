package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/salamey/salamey/internal/charmdocs"
	"github.com/spf13/cobra"
)

var docsCmd = &cobra.Command{
	Use:   "docs [slug]",
	Short: "Browse the SALAMEY developer docs catalog",
	Long: `Browse the SALAMEY developer docs catalog.

By default, SALAMEY reads the local cache in docs/charm. Use --live to fetch
the current remote catalog, or --remote to provide a compatible contents API
endpoint. SALAMEY_DOCS_URL and CRUSH_DOCS_URL can also configure the endpoint.`,
	Args: cobra.MaximumNArgs(1),
	Example: `
# List cached local docs
salamey docs

# Render one cached doc
salamey docs bubbletea

# List live docs
salamey docs --live

# Render via explicit subcommand
salamey docs render glamour
  `,
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return runDocsList(cmd)
		}
		return runDocsRender(cmd, args[0])
	},
}

var docsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List SALAMEY docs",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		return runDocsList(cmd)
	},
}

var docsRenderCmd = &cobra.Command{
	Use:   "render <slug>",
	Short: "Render one SALAMEY doc with Glamour",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runDocsRender(cmd, args[0])
	},
}

func init() {
	docsCmd.PersistentFlags().IntP("width", "w", 0, "Markdown wrap width (0 = terminal width or 80)")
	docsCmd.PersistentFlags().String("remote", "", "Live remote docs contents endpoint")
	docsCmd.PersistentFlags().Bool("live", false, "Load the live SALAMEY docs catalog instead of the local cache")

	docsCmd.AddCommand(docsListCmd, docsRenderCmd)
	rootCmd.AddCommand(docsCmd)
}

func runDocsList(cmd *cobra.Command) error {
	catalog, err := loadDocsCatalog(cmd)
	if err != nil {
		return err
	}

	tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "SLUG\tTITLE\tPATH")
	for _, slug := range catalog.Slugs() {
		doc, ok := catalog.Document(slug)
		if !ok {
			continue
		}
		_, _ = fmt.Fprintf(
			tw,
			"%s\t%s\t%s\n",
			slug,
			doc.Title,
			relativeToRoot(catalog.Root(), doc.Path),
		)
	}
	return tw.Flush()
}

func runDocsRender(cmd *cobra.Command, slug string) error {
	catalog, err := loadDocsCatalog(cmd)
	if err != nil {
		return err
	}

	rendered, err := catalog.Render(slug, docsWidth(cmd))
	if err != nil {
		return err
	}

	_, err = fmt.Fprintln(cmd.OutOrStdout(), rendered)
	return err
}

func loadDocsCatalog(cmd *cobra.Command) (charmdocs.Catalog, error) {
	cwd, err := ResolveCwd(cmd)
	if err != nil {
		return charmdocs.Catalog{}, err
	}
	remote, _ := cmd.Flags().GetString("remote")
	live, _ := cmd.Flags().GetBool("live")
	if remote == "" {
		remote = os.Getenv("SALAMEY_DOCS_URL")
		if remote == "" {
			remote = os.Getenv("CRUSH_DOCS_URL")
		}
	}
	if live || remote != "" {
		if remote == "" {
			remote = charmdocs.DefaultRemoteEndpoint
		}
		return charmdocs.LoadRemote(cmd.Context(), remote)
	}
	return charmdocs.Load(cwd)
}

func docsWidth(cmd *cobra.Command) int {
	width, _ := cmd.Flags().GetInt("width")
	if width > 0 {
		return width
	}

	if columns := os.Getenv("COLUMNS"); columns != "" {
		if parsed, err := strconv.Atoi(columns); err == nil && parsed > 0 {
			return parsed
		}
	}

	return 80
}

func relativeToRoot(root, path string) string {
	if root == "" {
		return path
	}
	if strings.HasPrefix(root, "http://") || strings.HasPrefix(root, "https://") {
		return path
	}

	rel, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}

	return rel
}
