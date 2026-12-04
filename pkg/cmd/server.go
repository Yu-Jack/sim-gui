package cmd

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server"
	"github.com/spf13/cobra"
)

var (
	serverAddr    string
	dataDir       string
	dev           bool
	serverRuntime string
)

func defaultDataDir() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return "./data"
	}
	return filepath.Join(home, ".sim-gui", "data")
}

func resolveDataDir(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		dir = defaultDataDir()
	}
	if dir == "~" || strings.HasPrefix(dir, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if dir == "~" {
			dir = home
		} else {
			dir = filepath.Join(home, dir[2:])
		}
	}
	return filepath.Abs(dir)
}

func init() {
	serverCmd.Flags().StringVar(&serverAddr, "addr", "127.0.0.1:8080", "address to listen on")
	serverCmd.Flags().StringVar(&dataDir, "data-dir", defaultDataDir(), "directory to store data")
	serverCmd.Flags().BoolVar(&dev, "dev", false, "enable dev mode (do not serve static files)")
	serverCmd.Flags().StringVar(&serverRuntime, "runtime", "docker", "simulator runtime: docker or kubernetes")
	rootCmd.AddCommand(serverCmd)
}

var serverCmd = &cobra.Command{
	Use:   "server",
	Short: "Start the diagnostic UI server",
	RunE: func(cmd *cobra.Command, args []string) error {
		resolvedDir, err := resolveDataDir(dataDir)
		if err != nil {
			return err
		}
		return server.Run(serverAddr, resolvedDir, dev, serverRuntime)
	},
}
