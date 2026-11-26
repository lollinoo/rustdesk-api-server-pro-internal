package main

import (
	"os"

	"rustdesk-api-server-pro/cmd"
)

func main() {
	if err := cmd.RootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
