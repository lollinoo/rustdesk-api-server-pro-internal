package admin

import (
	"github.com/kataras/iris/v12"
	"github.com/kataras/iris/v12/mvc"
	"rustdesk-api-server-pro/app/model"
)

type IndexController struct {
	basicController
}

func (c *IndexController) BeforeActivation(b mvc.BeforeActivation) {
	b.Handle("POST", "/auth/logout", "HandleLogout")
	b.Handle("GET", "/userinfo", "HandleUserInfo")
}

func (c *IndexController) HandleUserInfo() mvc.Result {
	user := c.currentUser()
	return c.Success(iris.Map{
		"userId":   user.Id,
		"userName": user.Name,
	}, "ok")
}

func (c *IndexController) HandleLogout() mvc.Result {
	_, err := c.Db.ID(c.currentAuthToken().Id).Where("is_admin=1 AND status=1").Cols("status").Update(&model.AuthToken{})
	if err != nil {
		return c.Error(nil, err.Error())
	}
	return c.Success(nil, "ok")
}
