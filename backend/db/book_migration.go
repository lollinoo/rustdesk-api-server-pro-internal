package db

import (
	"context"

	"rustdesk-api-server-pro/app/model"
	"xorm.io/xorm"
)

// PreparePeerIdentity runs before Sync creates the unique modern contact index.
// NULL book IDs keep legacy contacts outside the index on both supported DBs.
func PreparePeerIdentity(engine *xorm.Engine) error {
	exists, err := engine.IsTableExist(&model.Peer{})
	if !exists || err != nil {
		return err
	}
	hasBook, err := engine.Dialect().IsColumnExist(engine.DB(), context.Background(), "peer", "ab_id")
	if !hasBook || err != nil {
		return err
	}
	_, err = engine.Transaction(func(s *xorm.Session) (any, error) {
		if _, err := s.Exec("UPDATE peer SET ab_id=NULL WHERE ab_id=0"); err != nil {
			return nil, err
		}
		var groups []struct {
			KeepID     int    `xorm:"keep_id"`
			AbID       int    `xorm:"ab_id"`
			UserID     int    `xorm:"user_id"`
			RustdeskID string `xorm:"rustdesk_id"`
		}
		err := s.SQL("SELECT MIN(id) AS keep_id, user_id, ab_id, rustdesk_id FROM peer WHERE ab_id > 0 GROUP BY user_id, ab_id, rustdesk_id HAVING COUNT(*) > 1").Find(&groups)
		if err != nil {
			return nil, err
		}
		// Existing edits targeted the first matching peer. Keep that row and
		// discard the later duplicate creation attempts.
		for _, g := range groups {
			if _, err := s.Where("user_id=? AND ab_id=? AND rustdesk_id=? AND id<>?", g.UserID, g.AbID, g.RustdeskID, g.KeepID).Delete(&model.Peer{}); err != nil {
				return nil, err
			}
		}
		return nil, nil
	})
	return err
}
