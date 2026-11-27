package admin

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kataras/iris/v12"
	"github.com/kataras/iris/v12/mvc"
	"rustdesk-api-server-pro/app/model"
	"xorm.io/xorm"
)

func TestSessionsFilterActiveTokenCreationDate(t *testing.T) {
	driver, dsn := "sqlite", filepath.Join(t.TempDir(), "sessions.db")
	if mysql := os.Getenv("RUSTDESK_TEST_MYSQL_DSN"); mysql != "" {
		driver, dsn = "mysql", mysql
	}
	engine, err := xorm.NewEngine(driver, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	if err := engine.Sync(new(model.User), new(model.AuthToken)); err != nil {
		t.Fatal(err)
	}
	user := &model.User{Username: "tester"}
	if _, err := engine.Insert(user); err != nil {
		t.Fatal(err)
	}
	for _, hours := range []int{1, -1} {
		if _, err := engine.Insert(&model.AuthToken{UserId: user.Id, Status: 1, RustdeskId: "client", Expired: time.Now().Add(time.Duration(hours) * time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	app := iris.New()
	m := mvc.New(app.Party("/"))
	m.Register(engine)
	m.Handle(new(SessionsController))
	if err := app.Build(); err != nil {
		t.Fatal(err)
	}
	for _, params := range []string{"", "?created_at%5B0%5D=2000-01-01&created_at%5B1%5D=2100-01-01", "?username=tester"} {
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest("GET", "/sessions/list"+params, nil))
		var res struct {
			Code int
			Data struct {
				Total   int
				Records []struct{ Username string }
			}
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
		if res.Code != 200 || res.Data.Total != 1 || len(res.Data.Records) != 1 || res.Data.Records[0].Username != "tester" {
			t.Errorf("%s: %s", params, rec.Body)
		}
	}
}
