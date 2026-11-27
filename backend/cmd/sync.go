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
			new(model.AddressBook),
			new(model.AddressBookTag),
			new(model.MailLogs),
			new(model.VerifyCode),
			new(model.SystemSettings),
			new(model.MailTemplate),
		}
		err = engine.Sync(models...)
		if err != nil {
			return fmt.Errorf("synchronize database schema: %w", err)
		}
		// Historical challenge bodies may remain after the template was deleted.
		_, err = engine.Where("contents <> '' AND (tpl_id IN (SELECT id FROM mail_template WHERE type IN (?, ?)) OR uuid IN (SELECT uuid FROM verify_code WHERE type = ?))", model.MAIL_TPL_TYPE_LOGIN_VERIFY, model.MAIL_TPL_TYPE_REGISTER_VERIFY, model.VC_TYPE_MAIL).Cols("contents").Update(&model.MailLogs{})
		if err != nil {
			return fmt.Errorf("redact historical verification mail: %w", err)
		}
		fmt.Println("Database tables sync success")
		return nil
	},
}

func init() {
	RootCmd.AddCommand(dbSyncCmd)
}
