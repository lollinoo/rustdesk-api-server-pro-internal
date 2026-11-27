package e2e

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"rustdesk-api-server-pro/app"
	"rustdesk-api-server-pro/app/model"
	"rustdesk-api-server-pro/config"

	"github.com/kataras/iris/v12"
	"xorm.io/xorm"
)

type bookFixture struct {
	t      *testing.T
	engine *xorm.Engine
	app    *iris.Application
}

func books(t *testing.T) *bookFixture {
	t.Helper()
	engine, err := xorm.NewEngine("sqlite", filepath.Join(t.TempDir(), "books.db")+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { engine.Close() })
	if err := engine.Sync(new(model.User), new(model.AuthToken), new(model.AddressBook), new(model.Peer), new(model.Tags), new(model.AddressBookTag), new(model.Device)); err != nil {
		t.Fatal(err)
	}
	application := iris.New()
	application.RegisterDependency(engine, config.GetDefaultServerConfig())
	app.SetRoute(application)
	if err := application.Build(); err != nil {
		t.Fatal(err)
	}
	f := &bookFixture{t, engine, application}
	for i := 1; i <= 2; i++ {
		f.insert(&model.User{Id: i, Username: fmt.Sprintf("account%d", i), Status: 1}, &model.AuthToken{UserId: i, Token: fmt.Sprintf("token%d", i), Status: 1, Expired: time.Now().Add(time.Hour)})
	}
	return f
}

func (f *bookFixture) insert(rows ...any) {
	f.t.Helper()
	if _, err := f.engine.Insert(rows...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *bookFixture) call(method, path, body string, account int) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer token%d", account))
	rec := httptest.NewRecorder()
	f.app.ServeHTTP(rec, req)
	return rec
}

func (f *bookFixture) success(method, path, body string, account int) {
	f.t.Helper()
	r := f.call(method, path, body, account)
	if r.Code != 200 || r.Body.Len() != 0 {
		f.t.Fatalf("%s %s returned %d %s", method, path, r.Code, r.Body)
	}
}

func TestPeerConnectionEdits(t *testing.T) {
	f := books(t)
	f.insert(&model.AddressBook{Guid: "book", UserId: 1})
	f.success("POST", "/api/ab/peer/add/book", `{"id":"a","alias":"saved"}`, 1)
	for _, enabled := range []bool{true, false} {
		value := ""
		if enabled {
			value = "22"
		}
		body := fmt.Sprintf(`{"id":"a","rdpPort":%q,"rdpUsername":%q,"loginName":%q,"same_server":%t,"forceAlwaysRelay":"%t"}`, value, value, value, enabled, enabled)
		f.success("PUT", "/api/ab/peer/update/book", body, 1)
		var list struct{ Data []map[string]any }
		rec := f.call("POST", "/api/ab/peers?ab=book", "", 1)
		decodeJSON(t, rec, &list)
		if len(list.Data) != 1 {
			t.Fatal(rec.Body)
		}
		for k, want := range map[string]any{"rdpPort": value, "rdpUsername": value, "loginName": value, "same_server": enabled, "forceAlwaysRelay": fmt.Sprint(enabled), "alias": "saved"} {
			if list.Data[0][k] != want {
				t.Errorf("%s = %v, want %v", k, list.Data[0][k], want)
			}
		}
	}
}

func TestCompleteLegacySnapshot(t *testing.T) {
	f := books(t)
	replace := func(data string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]string{"data": data})
		return f.call("POST", "/api/ab", string(body), 1)
	}
	seed := `{"peers":[{"id":"saved"}],"tags":["work"]}`
	for _, partial := range []string{`{"tags":[]}`, `{"peers":[]}`, `{"tags":null,"peers":[]}`, `{"tags":[],"peers":[{}]}`, `{"tags":[],"peers":[{"id":"a"},{"id":"a"}]}`} {
		if rec := replace(seed); rec.Code != 200 || rec.Body.Len() != 0 {
			t.Fatal(rec.Body)
		}
		rec := replace(partial)
		if rec.Code == 200 && rec.Body.Len() == 0 {
			t.Errorf("accepted incomplete snapshot %s", partial)
		}
		data := f.call("GET", "/api/ab", "", 1).Body.String()
		if !strings.Contains(data, "saved") || !strings.Contains(data, "work") {
			t.Errorf("lost snapshot after %s", partial)
		}
	}
	if rec := replace(`{"peers":[],"tags":[]}`); rec.Code != 200 || rec.Body.Len() != 0 {
		t.Fatal(rec.Body)
	}
}

func TestPeerStatusFilter(t *testing.T) {
	f := books(t)
	f.insert(&model.Peer{UserId: 1, RustdeskId: "online"}, &model.Peer{UserId: 1, RustdeskId: "offline"}, &model.Peer{UserId: 1, RustdeskId: "unknown"})
	f.insert(&model.Device{RustdeskId: "online", IsOnline: true}, &model.Device{RustdeskId: "offline"})
	for _, tc := range []struct {
		query string
		total int
	}{{"", 3}, {"?status=1", 1}, {"?status=0", 2}} {
		rec := f.call("GET", "/api/peers"+tc.query, "", 1)
		var list struct {
			Total int
			Data  []struct {
				ID     string
				Status int
			}
		}
		decodeJSON(t, rec, &list)
		if list.Total != tc.total || len(list.Data) != tc.total {
			t.Errorf("%s: %s", tc.query, rec.Body)
		}
		for _, p := range list.Data {
			if (p.ID == "online") != (p.Status == 1) {
				t.Errorf("peer %s reported %d", p.ID, p.Status)
			}
		}
	}
}
