package admin

import (
	"os"
	"rustdesk-api-server-pro/app/form/admin"
	"rustdesk-api-server-pro/app/form/api"
	"rustdesk-api-server-pro/app/service"
	"rustdesk-api-server-pro/config"
	"rustdesk-api-server-pro/helper/captcha"

	"github.com/kataras/iris/v12"
	"github.com/kataras/iris/v12/mvc"
)

type AuthController struct {
	basicController
	Cfg *config.ServerConfig
}

func (c *AuthController) PostAuthLogin() mvc.Result {
	var loginForm admin.LoginForm
	err := c.Ctx.ReadJSON(&loginForm)
	if err != nil {
		return c.Error(nil, err.Error())
	}

	auth := service.NewUserService(c.Cfg, c.Db)
	var result iris.Map
	if loginForm.Secret != "" {
		result = auth.Finish(api.LoginForm{Secret: loginForm.Secret, VerificationCode: loginForm.VerificationCode}, true, loginForm.Factor)
	} else {
		if os.Getenv("E2E_SKIP_CAPTCHA") != "true" && !captcha.VerifyCode(loginForm.CaptchaId, loginForm.Code) {
			return c.Error(nil, "CaptchaError")
		}
		result = auth.Start(api.LoginForm{Username: loginForm.Username, Password: loginForm.Password}, true)
	}
	if msg, ok := result["error"].(string); ok {
		if msg == "Username Or Password Error" {
			msg = "UsernameOrPasswordError"
		}
		return c.Error(nil, msg)
	}
	return c.Success(result, "ok")
}

func (c *AuthController) GetAuthCaptcha() mvc.Result {
	id, img := captcha.CreateCaptcha()
	return c.Success(iris.Map{
		"id":  id,
		"img": img,
	}, "ok")
}
