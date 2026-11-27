package service

import (
	"crypto/subtle"
	"errors"
	"strings"
	"time"

	"rustdesk-api-server-pro/app/form/api"
	"rustdesk-api-server-pro/app/model"
	"rustdesk-api-server-pro/config"
	"rustdesk-api-server-pro/util"

	"github.com/kataras/iris/v12"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"xorm.io/xorm"
)

const (
	passwordAttempts  = 10
	passwordWindow    = time.Minute
	challengeAttempts = 5
	challengeLifetime = 10 * time.Minute
)

var errCredentials = errors.New("Username Or Password Error")
var errVerification = errors.New("Verification Code Error")

type UserService struct {
	db      *xorm.Engine
	now     func() time.Time
	deliver func(model.User, string, string) error
}

func NewUserService(cfg *config.ServerConfig, engine *xorm.Engine) *UserService {
	return &UserService{db: engine, now: time.Now, deliver: func(user model.User, id, code string) error {
		return sendLoginCode(cfg.SmtpConfig, engine, user, id, code)
	}}
}

func sendLoginCode(cfg *config.SmtpConfig, engine *xorm.Engine, user model.User, id, code string) error {
	mail, err := NewMailService(cfg, engine)
	if err != nil {
		return err
	}
	tpl, err := mail.GetMailTemplateByType(model.MAIL_TPL_TYPE_LOGIN_VERIFY)
	if err != nil {
		return err
	}
	if tpl == nil || tpl.Id == 0 {
		return errors.New("Login email template unavailable")
	}
	return mail.Send(user.Id, tpl.Id, user.Email, id, map[string]string{"{$username}": user.Name, "{$code}": code, "{$expired}": "10"})
}

// LockAccount acquires the account's write lock before reading security state.
// A no-op update works on both SQLite and MySQL, including across processes.
func LockAccount(tx *xorm.Session, id int) (model.User, error) {
	var user model.User
	if _, err := tx.Exec("UPDATE `user` SET status = status WHERE id = ?", id); err != nil {
		return user, err
	}
	found, err := tx.ID(id).Get(&user)
	if err == nil && !found {
		err = errCredentials
	}
	return user, err
}

func (s *UserService) Start(f api.LoginForm, admin bool) iris.Map {
	var user model.User
	found, err := s.db.Where("username = ?", f.Username).Get(&user)
	if err != nil {
		return failure(err)
	}
	if !found || user.Status <= 0 || admin && !user.IsAdmin {
		return failure(errCredentials)
	}
	// Count attempts by the database identity, irrespective of proxy headers,
	// username collation or which login endpoint was used.
	now := s.now()
	_, err = s.db.Exec("UPDATE `user` SET login_attempts=0, login_window=? WHERE id=? AND login_window<=?", now.Add(passwordWindow).Unix(), user.Id, now.Unix())
	if err != nil {
		return failure(err)
	}
	res, err := s.db.Exec("UPDATE `user` SET login_attempts=login_attempts+1 WHERE id=? AND login_attempts<?", user.Id, passwordAttempts)
	if err != nil {
		return failure(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return failure(err)
	}
	if n == 0 || !util.PasswordVerify(f.Password, user.Password) {
		return failure(errCredentials)
	}

	var challenge model.VerifyCode
	result, err := s.db.Transaction(func(tx *xorm.Session) (interface{}, error) {
		current, err := LockAccount(tx, user.Id)
		if err != nil {
			return nil, err
		}
		if current.Status <= 0 || admin && !current.IsAdmin || current.Password != user.Password {
			return nil, errCredentials
		}
		switch current.LoginVerify {
		case "", model.LOGIN_ACCESS_TOKEN:
			return s.issue(tx, current, f, admin)
		case model.LOGIN_EMAIL_CHECK, model.LOGIN_TFA_CHECK:
			challenge = model.VerifyCode{UserId: current.Id, Uuid: util.GetUUID(), RustdeskId: f.RustdeskId, IsAdmin: admin, Status: model.VC_STATUS_UNUSED, Expired: s.now().Add(challengeLifetime), Type: model.VC_TYPE_2FA}
			if current.LoginVerify == model.LOGIN_EMAIL_CHECK {
				if current.Email == "" {
					return nil, errors.New("No Email Address")
				}
				challenge.Type = model.VC_TYPE_MAIL
				challenge.Code = strings.ToUpper(util.RandomString(6))
				if challenge.Code == "" {
					return nil, errVerification
				}
			} else if current.TwoFactorAuthSecret == "" {
				return nil, errVerification
			}
			if _, err := tx.Insert(&challenge); err != nil {
				return nil, err
			}
			user = current
			return iris.Map{"type": model.LOGIN_EMAIL_CHECK, "tfa_type": current.LoginVerify, "secret": challenge.Uuid}, nil
		default:
			return nil, errCredentials
		}
	})
	if err != nil {
		return failure(err)
	}
	if challenge.Type == model.VC_TYPE_MAIL {
		if err = s.deliver(user, challenge.Uuid, challenge.Code); err != nil {
			_, revokeErr := s.db.ID(challenge.Id).Cols("status").Update(&model.VerifyCode{Status: model.VC_STATUS_EXPIRED})
			if revokeErr != nil {
				return failure(revokeErr)
			}
			return failure(err)
		}
	}
	return result.(iris.Map)
}

func failure(err error) iris.Map { return iris.Map{"error": err.Error()} }

func (s *UserService) Finish(f api.LoginForm, admin bool, mode string) iris.Map {
	kind := model.VC_TYPE_MAIL
	if mode == model.LOGIN_TFA_CHECK {
		kind = model.VC_TYPE_2FA
	} else if mode != model.LOGIN_EMAIL_CHECK {
		return failure(errVerification)
	}
	if f.Secret == "" || f.VerificationCode == "" {
		return failure(errVerification)
	}
	var pending model.VerifyCode
	found, err := s.db.Where("uuid=? AND rustdesk_id=? AND type=? AND is_admin=? AND status=?", f.Secret, f.RustdeskId, kind, admin, model.VC_STATUS_UNUSED).Get(&pending)
	if err != nil {
		return failure(err)
	}
	if !found {
		return failure(errVerification)
	}
	result, err := s.db.Transaction(func(tx *xorm.Session) (interface{}, error) {
		user, err := LockAccount(tx, pending.UserId)
		if err != nil {
			return nil, err
		}
		if user.Status <= 0 || admin && !user.IsAdmin || user.LoginVerify != mode {
			return nil, errVerification
		}
		var challenge model.VerifyCode
		ok, err := tx.ID(pending.Id).Get(&challenge)
		if err != nil {
			return nil, err
		}
		now := s.now()
		if !ok || challenge.Status != model.VC_STATUS_UNUSED || !now.Before(challenge.Expired) || challenge.Attempts >= challengeAttempts {
			return nil, errVerification
		}
		valid := false
		if mode == model.LOGIN_TFA_CHECK {
			valid, _ = totp.ValidateCustom(f.VerificationCode, user.TwoFactorAuthSecret, now, totp.ValidateOpts{Period: 30, Skew: 1, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1})
		} else {
			valid = subtle.ConstantTimeCompare([]byte(challenge.Code), []byte(f.VerificationCode)) == 1
		}
		challenge.Attempts++
		if valid {
			challenge.Status = model.VC_STATUS_USED
		} else if challenge.Attempts >= challengeAttempts {
			challenge.Status = model.VC_STATUS_EXPIRED
		}
		n, err := tx.ID(challenge.Id).Where("status=?", model.VC_STATUS_UNUSED).Cols("attempts", "status").Update(&challenge)
		if err != nil {
			return nil, err
		}
		if n != 1 {
			return nil, errVerification
		}
		if !valid {
			return failure(errVerification), nil
		} // commit the failed attempt
		return s.issue(tx, user, f, admin)
	})
	if err != nil {
		return failure(err)
	}
	return result.(iris.Map)
}

func (s *UserService) issue(tx *xorm.Session, user model.User, f api.LoginForm, admin bool) (iris.Map, error) {
	scope := tx.Where("user_id=? AND status=1 AND is_admin=?", user.Id, admin)
	lifetime := 2 * time.Hour
	if !admin {
		scope.And("rustdesk_id=?", f.RustdeskId)
		lifetime = 90 * 24 * time.Hour
	}
	if _, err := scope.Cols("status").Update(&model.AuthToken{}); err != nil {
		return nil, err
	}
	token := util.RandomString(48)
	if token == "" {
		return nil, errors.New("Session generation failed")
	}
	session := model.AuthToken{UserId: user.Id, RustdeskId: f.RustdeskId, Uuid: f.Uuid, DeviceOs: f.DeviceInfo.OS, DeviceType: f.DeviceInfo.Type, DeviceName: f.DeviceInfo.Name, Token: token, Expired: s.now().Add(lifetime), IsAdmin: admin, Status: 1}
	if _, err := tx.Insert(&session); err != nil {
		return nil, err
	}
	if admin {
		return iris.Map{"token": token}, nil
	}
	return iris.Map{"access_token": token, "type": model.LOGIN_ACCESS_TOKEN, "user": iris.Map{"name": user.Username, "display_name": user.Name, "email": user.Email, "note": user.Note, "status": user.Status, "is_admin": false}}, nil
}
