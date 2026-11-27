package api

import (
	"rustdesk-api-server-pro/app/form/api"
	"rustdesk-api-server-pro/app/model"
	"rustdesk-api-server-pro/app/service"
	"rustdesk-api-server-pro/config"

	"github.com/kataras/iris/v12"
	"github.com/kataras/iris/v12/mvc"
)

type LoginController struct {
	basicController
	Cfg *config.ServerConfig
}

func (c *LoginController) BeforeActivation(b mvc.BeforeActivation) {
	b.Handle("GET", "/login-options", "HandleLoginOptions")
}

func (c *LoginController) PostLogin() mvc.Result {
	var loginForm api.LoginForm
	err := c.Ctx.ReadJSON(&loginForm)
	if err != nil {
		return mvc.Response{
			Object: iris.Map{
				"error": err.Error(),
			},
		}
	}

	userService := service.NewUserService(c.Cfg, c.Db)

	// {"type":"email_code","verificationCode":"666666","secret":""} // email
	if loginForm.Type == "email_code" && loginForm.VerificationCode != "" && loginForm.TfaCode == "" { // email_code 开始验证
		result := userService.Finish(loginForm, false, model.LOGIN_EMAIL_CHECK)
		return mvc.Response{
			Object: result,
		}
	}

	// {"type":"email_code","verificationCode":"747332","tfaCode":"747332","secret":""} // 2fa
	if loginForm.Type == "email_code" && loginForm.TfaCode != "" && loginForm.VerificationCode == loginForm.TfaCode { // tfa_code 开始验证
		result := userService.Finish(loginForm, false, model.LOGIN_TFA_CHECK)
		return mvc.Response{
			Object: result,
		}
	}

	if loginForm.Type == "email_code" {
		return mvc.Response{Object: iris.Map{"error": "Verification Code Error"}}
	}
	result := userService.Start(loginForm, false)
	return mvc.Response{
		Object: result,
	}
}

func (c *LoginController) HandleLoginOptions() mvc.Result {
	// This server uses local accounts and has no configured OIDC providers.
	return mvc.Response{Object: []string{}}
}
