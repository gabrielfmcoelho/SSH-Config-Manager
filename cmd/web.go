package cmd

import (
	"fmt"
	"net/http"
	"os/exec"
	"runtime"

	"github.com/gabrielfmcoelho/ssh-config-manager/internal/credstore"
	"github.com/gabrielfmcoelho/ssh-config-manager/internal/web"
	"github.com/spf13/cobra"
)

var (
	webPort int
	webOpen bool
)

var webCmd = &cobra.Command{
	Use:   "web",
	Short: "Start a local web UI for managing SSH config",
	RunE: func(cmd *cobra.Command, args []string) error {
		creds, err := credstore.Open(sshcmConfigDir())
		if err != nil {
			return fmt.Errorf("opening credential store: %w", err)
		}
		defer creds.Close()

		srv, err := web.NewServer(configPath, templateFS, creds)
		if err != nil {
			return fmt.Errorf("initializing web server: %w", err)
		}

		addr := fmt.Sprintf(":%d", webPort)
		url := fmt.Sprintf("http://localhost:%d", webPort)

		if webOpen {
			go openBrowser(url)
		}

		fmt.Printf("Starting sshcm web UI at %s\n", url)
		fmt.Println("Press Ctrl+C to stop")
		return http.ListenAndServe(addr, srv)
	},
}

func init() {
	webCmd.Flags().IntVar(&webPort, "port", 8080, "port to listen on")
	webCmd.Flags().BoolVar(&webOpen, "open", false, "open browser automatically")
	rootCmd.AddCommand(webCmd)
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "linux":
		cmd = exec.Command("xdg-open", url)
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	}
	if cmd != nil {
		cmd.Start()
	}
}
