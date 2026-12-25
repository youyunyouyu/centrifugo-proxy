// Package command provides Cobra commands for the centrifugo-proxy CLI.
package command

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

// Version is set at build time via -ldflags.
var Version = "dev"

// NewRootCommand creates the root Cobra command.
func NewRootCommand() *cobra.Command {
	rootCmd := &cobra.Command{
		Use:   "centrifugo-proxy",
		Short: "Centrifugo Proxy - gRPC Proxy service for Centrifugo",
		Long: `centrifugo-proxy is a gRPC Proxy service that receives proxy requests from Centrifugo
and routes them to configured handlers. It supports HTTP and Native Go handlers,
NATS message forwarding, and dynamic routing rules.`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	rootCmd.AddCommand(newVersionCommand())
	rootCmd.AddCommand(newConfigCommand())
	rootCmd.AddCommand(newServeCommand())

	return rootCmd
}

// Execute runs the root command.
func Execute() {
	cmd := NewRootCommand()
	if err := cmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
