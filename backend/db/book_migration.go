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

// MigratePersonalBooks recognizes the private books created by earlier clients.
// Keep the first personal GUID and move all distinct contacts and tags to it.
// Other private books and shared books retain their identities.
func MigratePersonalBooks(engine *xorm.Engine) error {
	_, err := engine.Transaction(func(s *xorm.Session) (any, error) {
		var old []model.AddressBook
		if err := s.Where("personal_owner IS NULL AND name=? AND (shared IS NULL OR shared=0)", model.PersonalAddressBookName).Asc("user_id", "id").Find(&old); err != nil {
			return nil, err
		}
		for _, ab := range old {
			var personal model.AddressBook
			exists, err := s.Where("personal_owner=?", ab.UserId).Get(&personal)
			if err != nil {
				return nil, err
			}
			if !exists {
				if _, err := s.Table(&model.AddressBook{}).ID(ab.Id).Update(map[string]any{"personal_owner": ab.UserId}); err != nil {
					return nil, err
				}
				continue
			}
			if err := mergePersonalBook(s, ab, personal.Id); err != nil {
				return nil, err
			}
		}
		return nil, nil
	})
	return err
}

func mergePersonalBook(s *xorm.Session, duplicate model.AddressBook, canonical int) error {
	// Resolve collisions first so the peer uniqueness constraint stays live.
	// An existing canonical contact or tag takes precedence over another copy.
	for _, entity := range []struct{ table, key string }{{"peer", "rustdesk_id"}, {"address_book_tag", "name"}} {
		var collisions []int
		err := s.SQL("SELECT d.id FROM "+entity.table+" AS d WHERE d.user_id=? AND d.ab_id=? AND EXISTS (SELECT 1 FROM "+entity.table+" AS c WHERE c.user_id=d.user_id AND c.ab_id=? AND c."+entity.key+"=d."+entity.key+")", duplicate.UserId, duplicate.Id, canonical).Find(&collisions)
		if err != nil {
			return err
		}
		for _, id := range collisions {
			if _, err := s.Exec("DELETE FROM "+entity.table+" WHERE id=?", id); err != nil {
				return err
			}
		}
		if _, err := s.Exec("UPDATE "+entity.table+" SET ab_id=? WHERE ab_id=? AND user_id=?", canonical, duplicate.Id, duplicate.UserId); err != nil {
			return err
		}
	}
	if _, err := s.Where("ab_id=?", duplicate.Id).Delete(&model.AddressBookGrant{}); err != nil {
		return err
	}
	_, err := s.ID(duplicate.Id).Delete(&model.AddressBook{})
	return err
}
