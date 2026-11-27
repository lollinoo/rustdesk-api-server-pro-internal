package api

import (
	"rustdesk-api-server-pro/app/model"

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
