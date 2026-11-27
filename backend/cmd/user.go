package cmd

import (
	"fmt"
	"rustdesk-api-server-pro/app/model"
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
	Use:   "add",
	Short: "add user [ add username password][--admin]",
	RunE: func(cmd *cobra.Command, args []string) error {
		username := args[0]
		password, _ := util.Password(args[1])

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
		_, err = engine.Insert(user)
		if err != nil {
			return fmt.Errorf("add user: %w", err)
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
