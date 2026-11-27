package cmd

import (
	"fmt"
	"rustdesk-api-server-pro/app/model"
	"rustdesk-api-server-pro/config"
	"rustdesk-api-server-pro/db"

	"github.com/spf13/cobra"
)

var dbSyncCmd = &cobra.Command{
	Use:          "sync",
	Short:        "The api-server database synchronization",
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg := config.GetServerConfig()
		engine, err := db.NewEngine(cfg.Db)
		if err != nil {
			return fmt.Errorf("open database: %w", err)
		}
		if err := db.CheckUsernameCollisions(engine); err != nil {
			return err
		}
		models := []interface{}{
			new(model.User),
			new(model.Peer),
			new(model.Tags),
			new(model.AuthToken),
			new(model.Audit),
			new(model.AuditAlarm),
			new(model.AuditNonce),
			new(model.FileTransfer),
			new(model.Device),
			new(model.AddressBook), new(model.AddressBookGrant),
			new(model.AddressBookTag),
			new(model.MailLogs),
			new(model.VerifyCode),
			new(model.SystemSettings),
			new(model.MailTemplate),
		}
		if err := db.PreparePeerIdentity(engine); err != nil {
			return fmt.Errorf("prepare peer identities: %w", err)
		}
		err = engine.Sync(models...)
		if err != nil {
			return fmt.Errorf("synchronize database schema: %w", err)
		}
		if err := db.MigratePersonalBooks(engine); err != nil {
			return fmt.Errorf("reconcile personal books: %w", err)
		}
		fmt.Println("Database tables sync success")
		return nil
	},
}

func init() {
	RootCmd.AddCommand(dbSyncCmd)
}
