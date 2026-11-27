package cmd

import (
	"fmt"
	"rustdesk-api-server-pro/app/model"
	"rustdesk-api-server-pro/app/service"
	"rustdesk-api-server-pro/config"
	"rustdesk-api-server-pro/db"
	"rustdesk-api-server-pro/util"

	"github.com/spf13/cobra"
)

var userCmd = &cobra.Command{
	Use:   "user",
	Short: "User management",
}

var isAdmin bool

var userAddCmd = &cobra.Command{
	Use:          "add",
	Short:        "add user [ add username password][--admin]",
	Args:         cobra.ExactArgs(2),
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		username := args[0]
		if username == "" || args[1] == "" {
			return fmt.Errorf("username and password are required")
		}
		password, err := util.Password(args[1])
		if err != nil {
			return fmt.Errorf("hash password: %w", err)
		}

		user := &model.User{
			Username:        username,
			Password:        password,
			Name:            username,
			LicensedDevices: 0,
			LoginVerify:     model.LOGIN_ACCESS_TOKEN,
			IsAdmin:         isAdmin,
			Status:          1,
		}
		cfg, err := config.GetServerConfig()
		if err != nil {
			return err
		}
		engine, err := db.NewEngine(cfg.Db)
		if err != nil {
			return fmt.Errorf("open database: %w", err)
		}
		err = service.InsertAccount(engine, user)
		if err != nil {
			return fmt.Errorf("create user: %w", err)
		}
		fmt.Println("Add success")
		return nil
	},
}

func init() {
	userAddCmd.Flags().BoolVarP(&isAdmin, "admin", "a", false, "Set user admin")
	userCmd.AddCommand(userAddCmd)
	RootCmd.AddCommand(userCmd)
}
