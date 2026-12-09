package cmd

import (
	"github.com/Yu-Jack/sim-gui/pkg/mcpbridge"
	"github.com/spf13/cobra"
)

func init() {
	var serverURL string
	var insecure bool
	var headerFile string
	bridge := &cobra.Command{
		Use:   "mcp-bridge",
		Short: "Connect local MCP clients to a remote sim-gui server",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return mcpbridge.RunWithHeaders(cmd.Context(), serverURL, insecure, headerFile)
		},
	}
	bridge.Flags().StringVar(&serverURL, "url", "", "remote sim-gui base URL")
	bridge.Flags().BoolVar(&insecure, "insecure", false, "disable TLS certificate verification (trusted testing only)")
	bridge.Flags().StringVar(&headerFile, "header-file", "", "file containing HTTP headers to send to the remote server")
	_ = bridge.MarkFlagRequired("url")
	rootCmd.AddCommand(bridge)
}
