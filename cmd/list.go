package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/lipgloss/table"
	"github.com/gabrielfmcoelho/ssh-config-manager/internal/credstore"
	"github.com/gabrielfmcoelho/ssh-config-manager/internal/sshconfig"
	"github.com/spf13/cobra"
)

var listCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Short:   "List SSH hosts in a formatted table",
	RunE: func(cmd *cobra.Command, args []string) error {
		entries, err := sshconfig.ParseFile(configPath)
		if err != nil {
			return fmt.Errorf("parsing SSH config: %w", err)
		}
		if len(entries) == 0 {
			fmt.Println("No host entries found.")
			return nil
		}

		var tagMap map[string][]string
		var descMap map[string]string
		if creds, err := credstore.Open(sshcmConfigDir()); err == nil {
			defer creds.Close()
			tagMap, _ = creds.GetAllTags()
			descMap, _ = creds.GetAllDescriptions()
		}

		printTable(entries, tagMap, descMap)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(listCmd)
}

func printTable(entries []sshconfig.HostEntry, tagMap map[string][]string, descMap map[string]string) {
	headers := []string{"Host", "Description", "HostName", "Tags"}

	rows := make([][]string, len(entries))
	for i, e := range entries {
		tags := "-"
		if t := tagMap[e.Host]; len(t) > 0 {
			var lines []string
			for j := 0; j < len(t); j += 2 {
				if j+1 < len(t) {
					lines = append(lines, t[j]+", "+t[j+1])
				} else {
					lines = append(lines, t[j])
				}
			}
			tags = strings.Join(lines, "\n")
		}
		desc := "-"
		if d := descMap[e.Host]; d != "" {
			desc = d
		}
		rows[i] = []string{e.Host, desc, e.HostName, tags}
	}

	headerStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12")).Padding(0, 1)
	cellStyle := lipgloss.NewStyle().Padding(0, 1)

	t := table.New().
		Border(lipgloss.NormalBorder()).
		BorderStyle(lipgloss.NewStyle().Foreground(lipgloss.Color("240"))).
		Headers(headers...).
		Rows(rows...).
		StyleFunc(func(row, col int) lipgloss.Style {
			if row == table.HeaderRow {
				return headerStyle
			}
			return cellStyle
		})

	fmt.Fprintln(os.Stdout, t)
}
