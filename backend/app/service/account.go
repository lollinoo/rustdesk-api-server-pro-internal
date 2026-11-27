package service

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"github.com/pquerna/otp/totp"
	"modernc.org/sqlite"
	"rustdesk-api-server-pro/app/form/admin"
	"rustdesk-api-server-pro/app/model"
	"rustdesk-api-server-pro/util"
	"xorm.io/xorm"
)

// InsertAccount relies on the same database collation and uniqueness constraint
// used by username lookups. Identical names cannot race between CLI and HTTP.
func InsertAccount(engine *xorm.Engine, user *model.User) error {
	if strings.TrimSpace(user.Username) == "" || utf8.RuneCountInString(user.Username) > 50 {
		return errors.New("Invalid username")
	}
	if _, err := engine.Insert(user); err != nil {
		var my *mysql.MySQLError
		var sq *sqlite.Error
		if errors.As(err, &my) && my.Number == 1062 || errors.As(err, &sq) && sq.Code() == 2067 {
			return errors.New("UserExists")
		}
		return err
	}
	return nil
}

func applyProfile(u *model.User, form admin.UserForm) error {
	if form.Username != "" && form.Username != u.Username {
		return errors.New("Username cannot be changed")
	}
	if form.Status < -1 || form.Status > 1 {
		return errors.New("Invalid status")
	}
	if form.Name != "" {
		u.Name = form.Name
	} else if u.Name == "" {
		u.Name = u.Username
	}
	if form.Email != nil {
		u.Email = *form.Email
	}
	if form.Note != nil {
		u.Note = *form.Note
	}
	u.Status = form.Status
	u.IsAdmin = form.IsAdmin
	u.LicensedDevices = max(0, form.LicensedDevices)
	if u.LoginVerify != model.LOGIN_TFA_CHECK {
		// Older versions retained dormant seeds after disabling TOTP.
		u.TwoFactorAuthSecret = ""
	}
	if form.LoginVerify != "" {
		u.LoginVerify = form.LoginVerify
	}
	switch u.LoginVerify {
	case "", model.LOGIN_ACCESS_TOKEN:
		u.TwoFactorAuthSecret = ""
	case model.LOGIN_EMAIL_CHECK:
		if strings.TrimSpace(u.Email) == "" {
			return errors.New("No Email Address")
		}
		u.TwoFactorAuthSecret = ""
	case model.LOGIN_TFA_CHECK:
		if form.TwoFactorAuthSecret != "" {
			if !totp.Validate(form.TwoFactorAuthCode, form.TwoFactorAuthSecret) {
				return errors.New("TFA_Validate_Err")
			}
			u.TwoFactorAuthSecret = form.TwoFactorAuthSecret
		}
		if u.TwoFactorAuthSecret == "" {
			return errors.New("TFA_Validate_Err")
		}
	default:
		return errors.New("Invalid verification mode")
	}
	return nil
}

func AddAccount(engine *xorm.Engine, form admin.UserForm) error {
	if form.Password == "" {
		return errors.New("PasswordEmpty")
	}
	if strings.TrimSpace(form.Username) == "" {
		return errors.New("UsernameEmpty")
	}
	u := model.User{Username: form.Username, LoginVerify: model.LOGIN_ACCESS_TOKEN}
	if err := applyProfile(&u, form); err != nil {
		return err
	}
	hash, err := util.Password(form.Password)
	if err != nil {
		return err
	}
	u.Password = hash
	return InsertAccount(engine, &u)
}

func EditAccount(engine *xorm.Engine, form admin.UserForm) error {
	if form.Id <= 0 {
		return errors.New("DataError")
	}
	var hash string
	if form.Password != "" {
		var err error
		hash, err = util.Password(form.Password)
		if err != nil {
			return err
		}
	}
	_, err := engine.Transaction(func(tx *xorm.Session) (interface{}, error) {
		old, err := LockAccount(tx, form.Id)
		if err != nil {
			return nil, err
		}
		next := old
		if err = applyProfile(&next, form); err != nil {
			return nil, err
		}
		if hash != "" {
			next.Password = hash
		}
		if _, err = tx.ID(old.Id).Cols("password", "name", "email", "note", "licensed_devices", "login_verify", "tfa_secret", "status", "is_admin").Update(&next); err != nil {
			return nil, err
		}
		factorChanged := next.LoginVerify != old.LoginVerify ||
			(old.LoginVerify == model.LOGIN_TFA_CHECK && next.TwoFactorAuthSecret != old.TwoFactorAuthSecret) ||
			(old.LoginVerify == model.LOGIN_EMAIL_CHECK && next.Email != old.Email)
		sensitive := hash != "" || next.Status != old.Status || next.IsAdmin != old.IsAdmin || factorChanged
		if sensitive {
			if _, err = tx.Where("user_id=? AND status=1", old.Id).Cols("status").Update(&model.AuthToken{}); err != nil {
				return nil, err
			}
			if _, err = tx.Where("user_id=? AND status=?", old.Id, model.VC_STATUS_UNUSED).Cols("status").Update(&model.VerifyCode{Status: model.VC_STATUS_EXPIRED}); err != nil {
				return nil, err
			}
		}
		return nil, nil
	})
	return err
}
