package service

import (
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
	"rustdesk-api-server-pro/app/form/api"
	"rustdesk-api-server-pro/app/model"
	"rustdesk-api-server-pro/config"
	"xorm.io/xorm"
)

func authFixture(t *testing.T, mode string) (*UserService, api.LoginForm, *model.User) {
	t.Helper()
	engine, err := xorm.NewEngine("sqlite", filepath.Join(t.TempDir(), "auth.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { engine.Close() })
	if err = engine.Sync(&model.User{}, &model.VerifyCode{}, &model.AuthToken{}); err != nil {
		t.Fatal(err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("test"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	u := &model.User{Username: "alice", Password: string(hash), Status: 1, IsAdmin: true, Email: "alice@example.test", LoginVerify: mode, TwoFactorAuthSecret: "JBSWY3DPEHPK3PXP"}
	if _, err = engine.Insert(u); err != nil {
		t.Fatal(err)
	}
	s := NewUserService(config.GetDefaultServerConfig(), engine)
	return s, api.LoginForm{Username: u.Username, Password: "test", RustdeskId: "fixture"}, u
}

func TestAdminFactorLifecycle(t *testing.T) {
	for _, mode := range []string{model.LOGIN_ACCESS_TOKEN, model.LOGIN_EMAIL_CHECK, model.LOGIN_TFA_CHECK} {
		t.Run(mode, func(t *testing.T) {
			s, f, u := authFixture(t, mode)
			now := time.Now().Truncate(time.Second)
			s.now = func() time.Time { return now }
			var code string
			s.deliver = func(_ model.User, _ string, c string) error { code = c; return nil }
			result := s.Start(f, true)
			if mode == model.LOGIN_ACCESS_TOKEN {
				if result["token"] == nil {
					t.Fatal(result)
				}
				return
			}
			if result["tfa_type"] != mode || result["token"] != nil {
				t.Fatal("pending challenge expected", result)
			}
			count, err := s.db.Count(&model.AuthToken{})
			if err != nil || count != 0 {
				t.Fatal(count, err)
			}
			f.Secret = result["secret"].(string)
			if mode == model.LOGIN_TFA_CHECK {
				code, err = totp.GenerateCode(u.TwoFactorAuthSecret, now)
				if err != nil {
					t.Fatal(err)
				}
			}
			f.VerificationCode = code
			var wg sync.WaitGroup
			successes := make(chan bool, 2)
			for i := 0; i < 2; i++ {
				wg.Add(1)
				go func() { defer wg.Done(); successes <- s.Finish(f, true, mode)["token"] != nil }()
			}
			wg.Wait()
			close(successes)
			n := 0
			for success := range successes {
				if success {
					n++
				}
			}
			if n != 1 {
				t.Fatalf("issued %d sessions", n)
			}
			f.Secret = s.Start(f, true)["secret"].(string)
			now = now.Add(11 * time.Minute)
			if s.Finish(f, true, mode)["token"] != nil {
				t.Fatal("expired challenge accepted")
			}
		})
	}
}

func TestAttemptsRecoverAndAreIsolated(t *testing.T) {
	s, f, u := authFixture(t, model.LOGIN_EMAIL_CHECK)
	now := time.Now()
	s.now = func() time.Time { return now }
	var code string
	s.deliver = func(_ model.User, _ string, c string) error { code = c; return nil }
	other := *u
	other.Id = 0
	other.Username = "bob"
	if _, err := s.db.Insert(&other); err != nil {
		t.Fatal(err)
	}
	f.Password = "incorrect"
	for i := 0; i < passwordAttempts; i++ {
		s.Start(f, false)
	}
	f.Password = "test"
	if s.Start(f, false)["secret"] != nil {
		t.Fatal("account limit did not hold")
	}
	f.Username = other.Username
	if s.Start(f, false)["secret"] == nil {
		t.Fatal("independent account blocked")
	}
	f.Username = u.Username
	now = now.Add(passwordWindow)
	f.Secret = s.Start(f, false)["secret"].(string)
	f.VerificationCode = "incorrect"
	for i := 0; i < challengeAttempts; i++ {
		if s.Finish(f, false, model.LOGIN_EMAIL_CHECK)["access_token"] != nil {
			t.Fatal("unexpected session")
		}
	}
	f.VerificationCode = code
	if s.Finish(f, false, model.LOGIN_EMAIL_CHECK)["access_token"] != nil {
		t.Fatal("challenge limit did not hold")
	}
}

func TestReplacementRollback(t *testing.T) {
	for _, operation := range []string{"UPDATE", "INSERT"} {
		t.Run(operation, func(t *testing.T) {
			s, f, u := authFixture(t, model.LOGIN_ACCESS_TOKEN)
			first := s.Start(f, false)["access_token"]
			u.LoginVerify = model.LOGIN_EMAIL_CHECK
			if _, err := s.db.ID(u.Id).Cols("login_verify").Update(u); err != nil {
				t.Fatal(err)
			}
			s.deliver = func(_ model.User, _ string, c string) error { f.VerificationCode = c; return nil }
			f.Secret = s.Start(f, false)["secret"].(string)
			if _, err := s.db.Exec("CREATE TRIGGER storage_failure BEFORE " + operation + " ON auth_token BEGIN SELECT RAISE(ABORT,'fixture'); END"); err != nil {
				t.Fatal(err)
			}
			if s.Finish(f, false, model.LOGIN_EMAIL_CHECK)["access_token"] != nil {
				t.Fatal("uncommitted session returned")
			}
			count, err := s.db.Where("token=? AND status=1", first).Count(&model.AuthToken{})
			if err != nil || count != 1 {
				t.Fatal(count, err)
			}
			if _, err = s.db.Exec("DROP TRIGGER storage_failure"); err != nil {
				t.Fatal(err)
			}
			if s.Finish(f, false, model.LOGIN_EMAIL_CHECK)["access_token"] == nil {
				t.Fatal("challenge lost on rollback")
			}
		})
	}
}

func TestConcurrentPasswordLoginsHaveOneActiveSession(t *testing.T) {
	s, f, _ := authFixture(t, model.LOGIN_ACCESS_TOKEN)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s.Start(f, false)["access_token"] == nil {
				t.Error("login failed")
			}
		}()
	}
	wg.Wait()
	count, err := s.db.Where("status=1").Count(&model.AuthToken{})
	if err != nil || count != 1 {
		t.Fatal(count, err)
	}
}
