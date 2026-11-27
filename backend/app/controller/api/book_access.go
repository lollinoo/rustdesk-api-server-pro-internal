package api

import (
	"errors"
	"modernc.org/sqlite"
	"rustdesk-api-server-pro/app/model"
	"time"

	"github.com/kataras/iris/v12"
	"github.com/kataras/iris/v12/mvc"
	"xorm.io/xorm"
)

const (
	readBook  = 1
	writeBook = 2
)

// The owner's access is implicit. Other accounts need an explicit grant on a
// shared book, limited by both the grant and the book's sharing rule.
func accessibleBooks(s *xorm.Session, userID, required int) *xorm.Session {
	return s.Table(&model.AddressBook{}).
		Join("LEFT", "address_book_grant", "address_book_grant.ab_id = address_book.id AND address_book_grant.user_id <> address_book.user_id AND address_book_grant.user_id = ?", userID).
		Where("address_book.user_id = ? OR (address_book.shared = 1 AND address_book.rule BETWEEN ? AND 3 AND address_book_grant.rule BETWEEN ? AND 3)", userID, required, required)
}

func (c *basicController) book(guid string, required int) (model.AddressBook, mvc.Result) {
	var ab model.AddressBook
	found, err := accessibleBooks(c.Db.Context(c.Ctx.Request().Context()), c.GetUser().Id, required).
		And("address_book.guid = ?", guid).Select("address_book.*").Get(&ab)
	if err != nil {
		return ab, mvc.Response{Code: iris.StatusInternalServerError, Object: iris.Map{"error": "could not load address book"}}
	}
	if !found {
		return ab, mvc.Response{Code: iris.StatusNotFound, Object: iris.Map{"error": "address book not found"}}
	}
	return ab, nil
}

// Take the owner's write lock before reading counts or the personal book. This
// gives all server instances the same ordering on MySQL and SQLite.
func (c *basicController) writeForOwner(owner int, change func(*xorm.Session) error) error {
	ctx := c.Ctx.Request().Context()
	deadline := time.Now().Add(5 * time.Second)
	for {
		session := c.Db.NewSession()
		session.Context(ctx)
		err := session.Begin()
		if err == nil {
			_, err = session.Exec("UPDATE `user` SET id=id WHERE id=?", owner)
		}
		if err == nil {
			err = change(session)
		}
		if err == nil {
			err = session.Commit()
		}
		session.Close() // rolls back an uncommitted change
		var sqliteErr *sqlite.Error
		if !errors.As(err, &sqliteErr) || sqliteErr.Code()&255 != 5 || time.Now().After(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func accountHasRoom(session *xorm.Session, owner int, replaceLegacy bool, incoming int) (bool, error) {
	var user model.User
	found, err := session.ID(owner).Get(&user)
	if err != nil || !found {
		return false, err
	}
	if user.LicensedDevices <= 0 {
		return true, nil
	}
	q := session.Where("user_id = ?", owner)
	if replaceLegacy {
		q.And("ab_id > 0")
	}
	count, err := q.Count(&model.Peer{})
	return count+int64(incoming) <= int64(user.LicensedDevices), err
}
