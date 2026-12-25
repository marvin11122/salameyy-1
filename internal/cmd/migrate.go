package cmd

import (
	"fmt"
	"text/tabwriter"

	"github.com/salamey/salamey/internal/config"
	"github.com/spf13/cobra"
)

var migrateCmd = &cobra.Command{
	Use:   "migrate",
	Short: "Import legacy compatibility config and data into SALAMEY",
	Example: `
# Preview the migration plan
salamey migrate --dry-run

# Import from a specific legacy project data directory
salamey migrate --from /path/to/project/.crush

# Overwrite existing SALAMEY targets
salamey migrate --force
  `,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		cwd, err := ResolveCwd(cmd)
		if err != nil {
			return err
		}

		sourceDataDir, _ := cmd.Flags().GetString("from")
		force, _ := cmd.Flags().GetBool("force")
		dryRun, _ := cmd.Flags().GetBool("dry-run")
		targetDataDir, _ := cmd.Flags().GetString("data-dir")

		report, err := config.Migrate(config.MigrationOptions{
			WorkingDir:    cwd,
			SourceDataDir: sourceDataDir,
			TargetDataDir: targetDataDir,
			Force:         force,
			DryRun:        dryRun,
		})
		if err != nil {
			return err
		}

		tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "LABEL\tSTATUS\tSOURCE\tDESTINATION")
		for _, step := range report.Steps {
			_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", step.Label, step.Status, step.Source, step.Destination)
		}
		_ = tw.Flush()

		if dryRun {
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "\nDry run only. Source data dir: %s\nTarget data dir: %s\n", report.SourceDataDir, report.TargetDataDir)
			return nil
		}

		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "\nImported legacy compatibility state from %s into %s\n", report.SourceDataDir, report.TargetDataDir)
		return nil
	},
}

func init() {
	migrateCmd.Flags().String("from", "", "Legacy project data directory to import from")
	migrateCmd.Flags().Bool("dry-run", false, "Preview the migration without writing files")
	migrateCmd.Flags().Bool("force", false, "Overwrite existing SALAMEY targets when safe")
	rootCmd.AddCommand(migrateCmd)
}
