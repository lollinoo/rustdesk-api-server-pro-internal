package cmd

import (
	"github.com/spf13/cobra"
	"rustdesk-api-server-pro/app"
)

var startCmd = &cobra.Command{
	Use:                   "start",
	Short:                 "Start the api-server",
	DisableFlagsInUseLine: true,
	SilenceUsage:          true,
	RunE: func(cmd *cobra.Command, args []string) error {
		_, err := app.StartServer()
		return err
	},
}

func init() {
	RootCmd.AddCommand(startCmd)
}
