package e2e

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kataras/iris/v12"
	"rustdesk-api-server-pro/app"
	"rustdesk-api-server-pro/app/model"
	"rustdesk-api-server-pro/config"
	"xorm.io/xorm"
)

func TestAuthRouteSurface(t *testing.T) {
	engine, err := xorm.NewEngine("sqlite", filepath.Join(t.TempDir(), "routes.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	a := iris.New()
	cfg := config.GetDefaultServerConfig()
	a.RegisterDependency(engine, cfg)
	app.SetRoute(a, cfg)
	if err = a.Build(); err != nil {
		t.Fatal(err)
	}
	private := map[string]bool{"/api/user": true, "/api/token": true, "/api/auth/token": true, "/admin/user": true, "/admin/token": true, "/admin/auth/token": true}
	for _, r := range a.GetRoutes() {
		if private[r.Path] {
			t.Errorf("registered internal accessor %s", r.Path)
		}
	}
	for _, m := range []interface{}{model.User{Password: "private-fixture", TwoFactorAuthSecret: "private-fixture"}, model.AuthToken{Token: "private-fixture"}, model.VerifyCode{Code: "private-fixture", Uuid: "private-fixture"}} {
		b, e := json.Marshal(m)
		if e != nil || strings.Contains(string(b), "private-fixture") {
			t.Fatal("credential serialization", e)
		}
	}
}

func TestAdminSessionLifecycle(t *testing.T) {
	for _, zone := range []int{-8, 9} {
		t.Run(time.FixedZone("fixture", zone*3600).String()+time.Duration(zone).String(), func(t *testing.T) {
			e, err := xorm.NewEngine("sqlite", filepath.Join(t.TempDir(), "sessions.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer e.Close()
			e.DatabaseTZ = time.FixedZone("database", zone*3600)
			if err = e.Sync(&model.User{}, &model.AuthToken{}, &model.VerifyCode{}); err != nil {
				t.Fatal(err)
			}
			u := model.User{Username: "admin", IsAdmin: true, Status: 1}
			if _, err = e.Insert(&u); err != nil {
				t.Fatal(err)
			}
			now := time.Now()
			rows := []model.AuthToken{
				{UserId: u.Id, Token: "client", Status: 1, Expired: now.Add(time.Hour)},
				{UserId: u.Id, Token: "operator", Status: 1, IsAdmin: true, Expired: now.Add(3 * time.Minute)},
				{UserId: u.Id, Token: "expired", Status: 1, IsAdmin: true, Expired: now.Add(-time.Minute)},
				{UserId: u.Id, Token: "second-client", Status: 1, Expired: now.Add(time.Hour)},
			}
			for i := range rows {
				if _, err = e.Insert(&rows[i]); err != nil {
					t.Fatal(err)
				}
			}
			a := iris.New()
			cfg := config.GetDefaultServerConfig()
			a.RegisterDependency(e, cfg)
			app.SetRoute(a, cfg)
			if err = a.Build(); err != nil {
				t.Fatal(err)
			}
			call := func(method, path, token, body string, want int) string {
				t.Helper()
				req := httptest.NewRequest(method, path, strings.NewReader(body))
				req.Header.Set("Authorization", token)
				req.Header.Set("Content-Type", "application/json")
				rec := httptest.NewRecorder()
				a.ServeHTTP(rec, req)
				if rec.Code != want {
					t.Fatalf("%s got %d: %s", path, rec.Code, rec.Body.String())
				}
				return rec.Body.String()
			}
			call("GET", "/admin/userinfo", "expired", "", http.StatusUnauthorized)
			call("GET", "/admin/userinfo", "operator", "", http.StatusOK)
			var session model.AuthToken
			ok, err := e.Where("token=?", "operator").Get(&session)
			if !ok || err != nil || session.Expired.Before(now.Add(115*time.Minute)) {
				t.Fatal("sliding expiry", session.Expired, err)
			}
			for _, body := range []string{`{"ids":[1]}`, `{"ids":[1,2,4]}`} {
				call("POST", "/admin/sessions/kill", "operator", body, http.StatusOK)
			}
			n, err := e.Where("is_admin=0 AND status=1").Count(&model.AuthToken{})
			if n != 0 || err != nil {
				t.Fatal("client revocation", n, err)
			}
			call("POST", "/admin/auth/logout", "operator", "{}", http.StatusOK)
			call("GET", "/admin/userinfo", "operator", "", http.StatusUnauthorized)
		})
	}
}
