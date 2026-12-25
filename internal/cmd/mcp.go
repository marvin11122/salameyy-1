package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/salamey/salamey/internal/agent/tools/mcp"
	"github.com/salamey/salamey/internal/permission"
	"github.com/spf13/cobra"
)

// mcpCmd is the parent command for MCP related operations.
var mcpCmd = &cobra.Command{
	Use:   "mcp",
	Short: "MCP (Model Context Protocol) commands",
	Long:  "Interact with MCP servers to list and read resources without going through the UI.",
}

// listCmd lists resources from a specified MCP server.
var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List resources from an MCP server",
	RunE: func(cmd *cobra.Command, args []string) error {
		// Resolve flags.
		name, _ := cmd.Flags().GetString("name")
		if name == "" {
			return fmt.Errorf("--name flag is required")
		}

		// Setup application context similar to other commands.
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, os.Kill)
		defer cancel()

		// Load configuration via setupApp (shared helper).
		appInstance, err := setupApp(cmd)
		if err != nil {
			return err
		}
		defer appInstance.Shutdown()

		cfg := appInstance.Config()

		// Initialize MCP clients with an auto‑approving permission service.
		perm := permission.NewPermissionService(cfg.WorkingDir(), true, nil)
		mcp.Initialize(ctx, perm, cfg)
		// Ensure initialization completed.
		if err := mcp.WaitForInit(ctx); err != nil {
			return fmt.Errorf("failed to initialize MCP: %w", err)
		}

		// List resources.
		resources, err := mcp.ListResources(ctx, cfg, name)

		if err != nil {
			return fmt.Errorf("failed to list MCP resources: %w", err)
		}
		if len(resources) == 0 {
			fmt.Println("No resources found")
			return nil
		}
		for _, r := range resources {
			if r == nil {
				continue
			}
			title := r.Title
			if title == "" {
				title = r.Name
			}
			if title == "" {
				title = r.URI
			}
			fmt.Printf("- %s (%s)\n", title, r.URI)
		}
		return nil
	},
}

// readCmd reads a specific resource from an MCP server.
var readCmd = &cobra.Command{
	Use:   "read",
	Short: "Read a resource from an MCP server",
	RunE: func(cmd *cobra.Command, args []string) error {
		name, _ := cmd.Flags().GetString("name")
		uri, _ := cmd.Flags().GetString("uri")
		if name == "" || uri == "" {
			return fmt.Errorf("both --name and --uri flags are required")
		}

		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, os.Kill)
		defer cancel()

		appInstance, err := setupApp(cmd)
		if err != nil {
			return err
		}
		defer appInstance.Shutdown()

		cfg := appInstance.Config()
		perm := permission.NewPermissionService(cfg.WorkingDir(), true, nil)
		mcp.Initialize(ctx, perm, cfg)
		// Ensure initialization completed.
		if err := mcp.WaitForInit(ctx); err != nil {
			return fmt.Errorf("failed to initialize MCP: %w", err)
		}

		contents, err := mcp.ReadResource(ctx, cfg, name, uri)
		if err != nil {
			return fmt.Errorf("failed to read MCP resource: %w", err)
		}
		for _, c := range contents {
			if c == nil {
				continue
			}
			if c.Text != "" {
				fmt.Print(c.Text)
			} else if len(c.Blob) > 0 {
				fmt.Print(string(c.Blob))
			}
		}
		return nil
	},
}

func init() {
	// Register the mcp parent command.
	rootCmd.AddCommand(mcpCmd)

	// Add subcommands.
	mcpCmd.AddCommand(listCmd)
	mcpCmd.AddCommand(readCmd)

	// Flags for list and read.
	listCmd.Flags().String("name", "", "Name of the MCP server (as defined in the config)")
	readCmd.Flags().String("name", "", "Name of the MCP server (as defined in the config)")
	readCmd.Flags().String("uri", "", "URI of the resource to read")
}
