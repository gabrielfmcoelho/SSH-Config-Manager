package main

import (
	"embed"

	"github.com/gabrielfmcoelho/ssh-config-manager/cmd"
)

//go:embed all:templates
var templateFS embed.FS

func main() {
	cmd.SetTemplateFS(templateFS)
	cmd.Execute()
}
