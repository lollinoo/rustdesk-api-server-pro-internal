package admin

import (
	"time"

	"rustdesk-api-server-pro/app/model"
	"rustdesk-api-server-pro/config"
	"rustdesk-api-server-pro/db"

	"github.com/kataras/iris/v12"
	"github.com/kataras/iris/v12/mvc"
	"xorm.io/xorm"
)

type SessionsController struct {
	basicController
}

func (c *SessionsController) BeforeActivation(b mvc.BeforeActivation) {
	b.Handle("GET", "/sessions/list", "HandleList")
	b.Handle("POST", "/sessions/kill", "HandleKill")
}

func (c *SessionsController) HandleList() mvc.Result {
	currentPage := c.Ctx.URLParamIntDefault("current", 1)
	pageSize := c.Ctx.URLParamIntDefault("size", 10)
	username := c.Ctx.URLParamDefault("username", "")
	created_at_0 := c.Ctx.URLParamDefault("created_at[0]", "")
	created_at_1 := c.Ctx.URLParamDefault("created_at[1]", "")
	now := time.Now().In(c.Db.DatabaseTZ).Format(config.TimeFormat)
	query := func() *xorm.Session {
		q := c.Db.Table(&model.AuthToken{})
		q.Join("INNER", &model.User{}, "auth_token.user_id = user.id")
		q.Where("auth_token.status = 1 and auth_token.is_admin = 0 and auth_token.expired > ?", now)
		if username != "" {
			q.Where("user.username = ?", username)
		}
		if created_at_0 != "" && created_at_1 != "" {
			q.Where("auth_token.created_at BETWEEN ? AND ?", created_at_0, created_at_1)
		}
		q.Desc("auth_token.id")
		return q
	}

	type Session struct {
		model.AuthToken `xorm:"extends"`
		model.User      `xorm:"extends"`
	}

	pagination := db.NewPagination(currentPage, pageSize)
	sessionList := make([]Session, 0)
	err := pagination.Paginate(query, &Session{}, &sessionList)
	if err != nil {
		return c.Error(nil, err.Error())
	}

	list := make([]iris.Map, 0)
	for _, s := range sessionList {
		list = append(list, iris.Map{
			"id":          s.AuthToken.Id,
			"username":    s.User.Username,
			"rustdesk_id": s.AuthToken.RustdeskId,
			"expired":     s.AuthToken.Expired.Format(config.TimeFormat),
			"created_at":  s.AuthToken.CreatedAt.Format(config.TimeFormat),
		})
	}
	return c.Success(iris.Map{
		"total":   pagination.TotalCount,
		"records": list,
		"current": currentPage,
		"size":    pageSize,
	}, "ok")
}

func (c *SessionsController) HandleKill() mvc.Result {
	type killParams struct {
		Ids []int `json:"ids"`
	}
	var params killParams
	err := c.Ctx.ReadJSON(&params)
	if err != nil {
		return c.Error(nil, err.Error())
	}
	if len(params.Ids) == 0 {
		return c.Error(nil, "DataError")
	}
	affected, err := c.Db.In("id", params.Ids).Where("is_admin=0 AND status=1").Cols("status").Update(&model.AuthToken{
		Status: 0,
	})
	if err != nil {
		return c.Error(nil, err.Error())
	}
	return c.Success(iris.Map{"revoked": affected}, "SessionKillSuccess")
}
