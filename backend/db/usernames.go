package db

import (
	"fmt"
	"rustdesk-api-server-pro/app/model"
	"xorm.io/xorm"
)

// CheckUsernameCollisions stops before schema changes so an operator can
// resolve ambiguous existing identities without deleting or merging accounts.
func CheckUsernameCollisions(e *xorm.Engine) error {
	exists, err := e.IsTableExist(&model.User{})
	if err != nil || !exists {
		return err
	}
	rows, err := e.QueryString("SELECT MIN(id) AS first_id, MAX(id) AS last_id FROM `user` GROUP BY username HAVING COUNT(*) > 1 LIMIT 1")
	if err != nil {
		return err
	}
	if len(rows) > 0 {
		return fmt.Errorf("duplicate username for account IDs %s and %s: give the accounts distinct usernames before running sync again", rows[0]["first_id"], rows[0]["last_id"])
	}
	return nil
}
