package middleware

import (
	"rustdesk-api-server-pro/app/model"
	"rustdesk-api-server-pro/config"
	"rustdesk-api-server-pro/helper"
	"time"

	"github.com/kataras/iris/v12"
	"github.com/kataras/iris/v12/middleware/jwt"
	"xorm.io/xorm"
)

func ApiAuth(app *iris.Application) iris.Handler {
	return func(context iris.Context) {
		db := helper.GetAppDependency(app, "*xorm.Engine").(*xorm.Engine)
		token := jwt.FromHeader(context)

		var authToken model.AuthToken
		get, err := db.Where("token = ? and expired > ? and status = 1 and is_admin = 0", token, time.Now().In(db.DatabaseTZ).Format(config.TimeFormat)).Get(&authToken)
		if err != nil {
			context.StopWithStatus(iris.StatusInternalServerError)
			return
		}
		if !get {
			context.StopWithText(iris.StatusUnauthorized, "Unauthorized")
			return
		}

		var user model.User
		get, err = db.Where("id = ? and status > 0", authToken.UserId).Get(&user)
		if err != nil {
			context.StopWithStatus(iris.StatusInternalServerError)
			return
		}
		if !get {
			context.StopWithText(iris.StatusNotAcceptable, "NotAcceptable")
			return
		}

		context.Values().Set(config.CurrentUserKey, &user)
		context.Values().Set(config.CurrentAuthTokenString, token)
		context.Values().Set(config.CurrentAuthToken, &authToken)
		context.Next()
	}
}

func AdminAuth(app *iris.Application) iris.Handler {
	return func(context iris.Context) {
		db := helper.GetAppDependency(app, "*xorm.Engine").(*xorm.Engine)
		token := context.GetHeader("Authorization")

		var authToken model.AuthToken
		get, err := db.Where("token = ? and expired > ? and status = 1 and is_admin = 1", token, time.Now().In(db.DatabaseTZ).Format(config.TimeFormat)).Get(&authToken)
		if err != nil {
			context.StopWithStatus(iris.StatusInternalServerError)
			return
		}
		if !get {
			context.StopWithText(iris.StatusUnauthorized, "Unauthorized")
			return
		}

		var user model.User
		get, err = db.Where("id = ? and status > 0 and is_admin = 1", authToken.UserId).Get(&user)
		if err != nil {
			context.StopWithStatus(iris.StatusInternalServerError)
			return
		}
		if !get {
			context.StopWithText(iris.StatusNotAcceptable, "NotAcceptable")
			return
		}

		now := time.Now()
		if !authToken.Expired.After(now) {
			context.StopWithStatus(iris.StatusUnauthorized)
			return
		}
		if authToken.Expired.Sub(now) <= 5*time.Minute {
			authToken.Expired = now.Add(2 * time.Hour)
			if _, err := db.ID(authToken.Id).Where("status=1").Cols("expired").Update(&authToken); err != nil {
				context.StopWithStatus(iris.StatusInternalServerError)
				return
			}
		}

		context.Values().Set(config.AdminUserKey, &user)
		context.Values().Set(config.AdminAuthTokenString, token)
		context.Values().Set(config.AdminAuthToken, &authToken)
		context.Next()
	}
}
