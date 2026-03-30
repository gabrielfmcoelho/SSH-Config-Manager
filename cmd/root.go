package cmd

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

var (
	configPath string
	templateFS embed.FS
)

func SetTemplateFS(fs embed.FS) {
	templateFS = fs
}

var rootCmd = &cobra.Command{
	Use:   "sshcm",
	Short: "SSH Config Manager — manage ~/.ssh/config from CLI or browser",
}

func init() {
	defaultConfig := filepath.Join(homeDir(), ".ssh", "config")
	rootCmd.PersistentFlags().StringVar(&configPath, "config", defaultConfig, "path to SSH config file")
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func homeDir() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return os.Getenv("HOME")
	}
	return h
}

func sshcmConfigDir() string {
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "sshcm")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "sshcm")
}
