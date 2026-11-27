package service

import (
	"github.com/pquerna/otp/totp"
	"os"
	"path/filepath"
	"rustdesk-api-server-pro/app/form/admin"
	"rustdesk-api-server-pro/app/model"
	"rustdesk-api-server-pro/db"
	"rustdesk-api-server-pro/util"
	"strings"
	"sync"
	"testing"
	"time"
	"xorm.io/xorm"
)

func TestAccountEditPreservesEnrollmentAndRevokesSecurityChanges(t *testing.T) {
	s, f, u := authFixture(t, model.LOGIN_TFA_CHECK)
	pending := s.Start(f, true)
	if pending["secret"] == nil {
		t.Fatal(pending)
	}
	if _, err := s.db.Insert(&model.AuthToken{UserId: u.Id, Status: 1}); err != nil {
		t.Fatal(err)
	}
	empty := ""
	form := admin.UserForm{Id: u.Id, Username: u.Username, Status: 1, IsAdmin: true, LoginVerify: u.LoginVerify, Name: "renamed", Email: &empty, Note: &empty}
	if err := EditAccount(s.db, form); err != nil {
		t.Fatal(err)
	}
	var current model.User
	found, err := s.db.ID(u.Id).Get(&current)
	if err != nil || !found || current.Email != "" || current.Note != "" || current.Name != "renamed" || current.TwoFactorAuthSecret != u.TwoFactorAuthSecret {
		t.Fatal("profile was not preserved", err)
	}
	verifyCount := func(n int64) {
		t.Helper()
		for _, table := range []interface{}{&model.AuthToken{}, &model.VerifyCode{}} {
			got, err := s.db.Where("user_id=? AND status=1", u.Id).Count(table)
			if got != n || err != nil {
				t.Errorf("active records %T: %d, %v", table, got, err)
			}
		}
	}
	verifyCount(1)
	form.Status = 0
	if err = EditAccount(s.db, form); err != nil {
		t.Fatal(err)
	}
	verifyCount(0)
	if s.Start(f, true)["secret"] != nil || s.Start(f, false)["secret"] != nil {
		t.Fatal("disabled account received a challenge")
	}
	form.Status = 1
	if err = EditAccount(s.db, form); err != nil {
		t.Fatal(err)
	}
	verifyCount(0)
}

func TestUsernameMigrationAndConcurrentCreation(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql"} {
		t.Run(driver, func(t *testing.T) {
			dsn := filepath.Join(t.TempDir(), "migration.db") + "?_pragma=busy_timeout(5000)"
			if driver == "mysql" {
				dsn = os.Getenv("RUSTDESK_TEST_EMPTY_MYSQL_DSN")
				if dsn == "" {
					t.Skip("requires an empty MySQL test database")
				}
			}
			engine, err := xorm.NewEngine(driver, dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer engine.Close()
			// CREATE, without IF NOT EXISTS, keeps an occupied database untouched.
			if _, err = engine.Exec("CREATE TABLE `user` (id INTEGER PRIMARY KEY, username VARCHAR(50))"); err != nil {
				t.Fatal(err)
			}
			defer engine.Exec("DROP TABLE `user`")
			if _, err = engine.Exec("INSERT INTO `user` (id,username) VALUES (1,'legacy'),(2,'legacy')"); err != nil {
				t.Fatal(err)
			}
			if err = db.CheckUsernameCollisions(engine); err == nil || !strings.Contains(err.Error(), "1 and 2") {
				t.Fatal("unclear migration error", err)
			}
			if _, err = engine.Exec("UPDATE `user` SET username='distinct' WHERE id=2"); err != nil {
				t.Fatal(err)
			}
			if err = db.CheckUsernameCollisions(engine); err != nil {
				t.Fatal(err)
			}
			// The original schema had an autoincrement primary key. Explicit IDs also
			// allow this small legacy fixture to run on both engines.
			if err = engine.Sync(&model.User{}); err != nil {
				t.Fatal(err)
			}
			var wg sync.WaitGroup
			results := make(chan error, 4)
			for i := 0; i < 4; i++ {
				wg.Add(1)
				go func(id int) {
					defer wg.Done()
					results <- InsertAccount(engine, &model.User{Id: id, Username: "new-user"})
				}(i + 3)
			}
			wg.Wait()
			close(results)
			successes := 0
			for err := range results {
				if err == nil {
					successes++
				} else if err.Error() != "UserExists" {
					t.Fatal(err)
				}
			}
			if successes != 1 {
				t.Fatal(successes)
			}
		})
	}
}

func TestPasswordAndFactorResetInvalidateBothCredentialKinds(t *testing.T) {
	for _, reset := range []string{"password", "factor"} {
		t.Run(reset, func(t *testing.T) {
			s, f, u := authFixture(t, model.LOGIN_TFA_CHECK)
			pending := s.Start(f, true)
			if pending["secret"] == nil {
				t.Fatal(pending)
			}
			if _, err := s.db.Insert(&model.AuthToken{UserId: u.Id, Status: 1}); err != nil {
				t.Fatal(err)
			}
			form := admin.UserForm{Id: u.Id, Username: u.Username, Status: 1, IsAdmin: true, LoginVerify: u.LoginVerify}
			if reset == "password" {
				form.Password = "replacement"
			} else {
				key, err := totp.Generate(totp.GenerateOpts{Issuer: "test", AccountName: u.Username})
				if err != nil {
					t.Fatal(err)
				}
				form.TwoFactorAuthSecret = key.Secret()
				form.TwoFactorAuthCode, err = totp.GenerateCode(key.Secret(), time.Now())
				if err != nil {
					t.Fatal(err)
				}
			}
			if err := EditAccount(s.db, form); err != nil {
				t.Fatal(err)
			}
			for _, table := range []interface{}{&model.AuthToken{}, &model.VerifyCode{}} {
				n, err := s.db.Where("user_id=? AND status=1", u.Id).Count(table)
				if err != nil || n != 0 {
					t.Fatal(table, n, err)
				}
			}
			var current model.User
			ok, err := s.db.ID(u.Id).Get(&current)
			if err != nil || !ok {
				t.Fatal(err)
			}
			if reset == "factor" && current.TwoFactorAuthSecret != form.TwoFactorAuthSecret {
				t.Fatal("factor reset failed")
			}
			if reset == "password" && !util.PasswordVerify(form.Password, current.Password) {
				t.Fatal("password reset failed")
			}
		})
	}
}

func TestReenrollmentRequiresConfirmedSeedAfterLegacyDisable(t *testing.T) {
	s, f, u := authFixture(t, model.LOGIN_ACCESS_TOKEN)
	// Old versions retained the secret after switching to password-only login.
	if u.TwoFactorAuthSecret == "" {
		t.Fatal("missing legacy fixture")
	}
	form := admin.UserForm{Id: u.Id, Username: u.Username, Status: 1, IsAdmin: true, LoginVerify: model.LOGIN_TFA_CHECK}
	if err := EditAccount(s.db, form); err == nil {
		t.Fatal("reenrollment without a confirmed seed")
	}
	var current model.User
	if found, err := s.db.ID(u.Id).Get(&current); err != nil || !found || current.LoginVerify != model.LOGIN_ACCESS_TOKEN {
		t.Fatal("failed enrollment changed the account")
	}
	token := s.Start(f, false)["access_token"]
	if token == nil {
		t.Fatal("missing initial session")
	}
	form.LoginVerify = model.LOGIN_ACCESS_TOKEN
	form.Name = "Updated name"
	if err := EditAccount(s.db, form); err != nil {
		t.Fatal(err)
	}
	count, err := s.db.Where("token=? AND status=1", token).Count(&model.AuthToken{})
	if err != nil || count != 1 {
		t.Fatal("cosmetic edit revoked a password-only session", err)
	}
}
