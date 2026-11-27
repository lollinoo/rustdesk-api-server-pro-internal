package cmd

import (
	"fmt"

	"rustdesk-api-server-pro/helper/github"
	"rustdesk-api-server-pro/helper/rustdesk"
	"rustdesk-api-server-pro/util"

	"github.com/spf13/cobra"
)

var rustdeskServerCmd = &cobra.Command{
	Use:   "rustdesk [command]",
	Short: "About rustdesk-server command",
}

var rustdeskInstallCmd = &cobra.Command{
	Use:          "install",
	Short:        "Download and run rustdesk-server",
	Long:         "This command will be download rustdesk-server from https://github.com/rustdesk/rustdesk-server/releases and run it.",
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := util.ReleaseClient(cmd.Flag("proxy").Value.String())
		if err != nil {
			return err
		}
		version := NormalizeRustdeskServerVersion(cmd.Flag("version").Value.String())
		if err := rustdesk.Install(client, rustdesk.GetRustdeskServerBinDir(), version); err != nil {
			return err
		}
		fmt.Println("The rustdesk-server has been initialized.")
		return nil
	},
}

var rustdeskStartCmd = &cobra.Command{
	Use:                   "start",
	Short:                 "Start the rustdesk-server",
	DisableFlagsInUseLine: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := rustdesk.StartServer(); err != nil {
			return err
		}
		fmt.Println("rustdesk-server started")
		return nil
	},
}

var rustdeskStopCmd = &cobra.Command{
	Use:                   "stop",
	Short:                 "Stop the rustdesk-server",
	DisableFlagsInUseLine: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := rustdesk.StopServer(); err != nil {
			return err
		}
		fmt.Println("rustdesk-server stopped")
		return nil
	},
}

var rustdeskRestartCmd = &cobra.Command{
	Use:                   "restart",
	Short:                 "Restart the rustdesk-server",
	DisableFlagsInUseLine: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := rustdesk.StopServer(); err != nil {
			return err
		}
		return rustdesk.StartServer()
	},
}

var rustdeskStatusCmd = &cobra.Command{
	Use:                   "status",
	Short:                 "Show rustdesk-server status",
	DisableFlagsInUseLine: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		running, err := rustdesk.Status()
		if err != nil {
			return err
		}
		fmt.Printf("ServerName\tIsRunning\nhbbr\t%t\nhbbs\t%t\n", running[0], running[1])
		return nil
	},
}

var rustdeskKeysCmd = &cobra.Command{
	Use:                   "keys",
	Short:                 "Show rustdesk-server keys",
	DisableFlagsInUseLine: true,
	Run: func(cmd *cobra.Command, args []string) {
		public, private := rustdesk.Keys()

		fmt.Println("public keys:")
		fmt.Println(public)

		fmt.Println("")

		fmt.Println("private keys:")
		fmt.Println(private)
	},
}

var rustdeskListCmd = &cobra.Command{
	Use:                   "list",
	Short:                 "List the releases rustdesk-server",
	DisableFlagsInUseLine: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := util.ReleaseClient(cmd.Flag("proxy").Value.String())
		if err != nil {
			return err
		}
		releases, err := github.GetReleases(client, "rustdesk/rustdesk-server")
		if err != nil {
			return err
		}
		fmt.Printf("%-20s%s\n", "Version", "Published")
		for _, release := range releases {
			fmt.Printf("%-20s%s\n", release.TagName, release.PublishedAt)
		}
		return nil
	},
}

func init() {
	rustdeskInstallCmd.Flags().StringP("proxy", "p", "", "Setting up a proxy to download rustdesk-server program (e.g [http|https|socks5]://proxy-host:port)")
	rustdeskInstallCmd.Flags().StringP("version", "v", "latest", "Setting the rustdesk-server program version")
	rustdeskServerCmd.AddCommand(rustdeskInstallCmd)
	rustdeskServerCmd.AddCommand(rustdeskStartCmd)
	rustdeskServerCmd.AddCommand(rustdeskStopCmd)
	rustdeskServerCmd.AddCommand(rustdeskRestartCmd)
	rustdeskServerCmd.AddCommand(rustdeskStatusCmd)
	rustdeskServerCmd.AddCommand(rustdeskKeysCmd)

	rustdeskListCmd.Flags().StringP("proxy", "p", "", "Setting up a proxy to download rustdesk-server program (e.g [http|https|socks5]://proxy-host:port)")
	rustdeskServerCmd.AddCommand(rustdeskListCmd)
	RootCmd.AddCommand(rustdeskServerCmd)
}
