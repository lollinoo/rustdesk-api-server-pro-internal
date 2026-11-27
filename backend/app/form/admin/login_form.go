package admin

type LoginForm struct {
	Secret           string `json:"secret"`
	Factor           string `json:"factor"`
	VerificationCode string `json:"verificationCode"`
	Username         string `json:"username"`
	Password         string `json:"password"`
	Code             string `json:"code"`
	CaptchaId        string `json:"captchaId"`
}
