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
		cfg, err := config.GetServerConfig()
		if err != nil {
			return err
		}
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
		// Older rows lack a send-time classification. A template may have been
		// renamed, reclassified or deleted since the message was delivered.
		_, err = engine.Where("contents <> '' AND retain_body = ?", false).Cols("contents").Update(&model.MailLogs{})
		if err != nil {
			return fmt.Errorf("redact historical verification mail: %w", err)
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
