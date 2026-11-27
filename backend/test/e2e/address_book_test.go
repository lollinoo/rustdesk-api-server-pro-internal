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
	cfg := config.GetDefaultServerConfig()
	cfg.Db.Dsn = filepath.Join(t.TempDir(), "books.db")
	engine, err := xorm.NewEngine(cfg.Db.Driver, cfg.Db.ConnectionString())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { engine.Close() })
	if err := engine.Sync(new(model.User), new(model.AuthToken), new(model.AddressBook), new(model.AddressBookGrant), new(model.Peer), new(model.Tags), new(model.AddressBookTag), new(model.Device)); err != nil {
		t.Fatal(err)
	}
	application := iris.New()
	application.RegisterDependency(engine, cfg)
	app.SetRoute(application, cfg)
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

func TestSharedBookGrants(t *testing.T) {
	f := books(t)
	for _, tc := range []struct {
		guid string
		rule int
	}{{"reader", 1}, {"writer", 2}, {"private", 0}} {
		ab := model.AddressBook{UserId: 1, Guid: tc.guid, Shared: true, Rule: 3}
		f.insert(&ab)
		if tc.rule != 0 {
			f.insert(&model.AddressBookGrant{AbId: ab.Id, UserId: 2, Rule: tc.rule})
		}
		f.insert(&model.Peer{UserId: 1, AbId: ab.Id, RustdeskId: tc.guid}, &model.AddressBookTag{UserId: 1, AbId: ab.Id, Name: "work"})
	}
	var profiles struct {
		Total int
		Data  []struct {
			Guid string
			Rule int
		}
	}
	decodeJSON(t, f.call("POST", "/api/ab/shared/profiles", "", 2), &profiles)
	if profiles.Total != 2 {
		t.Errorf("discovery returned %+v", profiles)
	}
	for _, p := range profiles.Data {
		if p.Guid == "private" || (p.Guid == "reader" && p.Rule != 1) || (p.Guid == "writer" && p.Rule != 2) {
			t.Errorf("unexpected grant %+v", p)
			continue
		}
		rec := f.call("POST", "/api/ab/peers?ab="+p.Guid, "", 2)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), p.Guid) {
			t.Errorf("%s: %d %s", p.Guid, rec.Code, rec.Body)
		}
		rec = f.call("POST", "/api/ab/tags/"+p.Guid, "", 2)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "work") {
			t.Errorf("%s: %d %s", p.Guid, rec.Code, rec.Body)
		}
	}
	for _, guid := range []string{"reader", "private", "missing"} {
		for _, op := range []struct{ method, route, body string }{
			{"POST", "tag/add", `{"name":"new"}`}, {"PUT", "tag/update", `{"name":"work","color":3}`},
			{"PUT", "tag/rename", `{"old":"work","new":"office"}`}, {"DELETE", "tag", `["work"]`},
			{"POST", "peer/add", `{"id":"added"}`}, {"PUT", "peer/update", `{"id":"reader","alias":"new"}`}, {"DELETE", "peer", `["reader"]`},
		} {
			rec := f.call(op.method, "/api/ab/"+op.route+"/"+guid, op.body, 2)
			if rec.Code != 404 {
				t.Errorf("%s %s %s: %d", op.method, op.route, guid, rec.Code)
			}
		}
	}
	f.success("POST", "/api/ab/tag/add/writer", `{"name":"team"}`, 2)
	f.success("POST", "/api/ab/peer/add/writer", `{"id":"added"}`, 2)
	if !strings.Contains(f.call("POST", "/api/ab/peers?ab=writer", "", 1).Body.String(), "added") {
		t.Error("owner cannot see writer addition")
	}
	n, err := f.engine.Where("ab_id=0").Count(&model.AddressBookTag{})
	if err != nil || n != 0 {
		t.Errorf("orphan count %d: %v", n, err)
	}
}

func TestAccountBookQuota(t *testing.T) {
	f := books(t)
	if _, err := f.engine.ID(1).Cols("licensed_devices").Update(&model.User{LicensedDevices: 2}); err != nil {
		t.Fatal(err)
	}
	f.insert(&model.AddressBook{UserId: 1, Guid: "a"}, &model.AddressBook{UserId: 1, Guid: "b"})
	legacy := `{"data":"{\"peers\":[{\"id\":\"legacy\"}],\"tags\":[]}"}`
	f.success("POST", "/api/ab", legacy, 1)
	done := make(chan *httptest.ResponseRecorder, 2)
	for _, book := range []string{"a", "b"} {
		go func(book string) { done <- f.call("POST", "/api/ab/peer/add/"+book, `{"id":"modern"}`, 1) }(book)
	}
	accepted := 0
	for i := 0; i < 2; i++ {
		r := <-done
		if r.Code == 200 && r.Body.Len() == 0 {
			accepted++
		} else if !strings.Contains(r.Body.String(), "exceed_max_devices") {
			t.Error(r.Body)
		}
	}
	if accepted != 1 {
		t.Errorf("accepted %d additions in final slot", accepted)
	}
	rec := f.call("POST", "/api/ab", `{"data":"{\"peers\":[{\"id\":\"one\"},{\"id\":\"two\"}],\"tags\":[]}"}`, 1)
	if !strings.Contains(rec.Body.String(), "licenses") {
		t.Errorf("legacy replacement exceeded shared quota: %s", rec.Body)
	}
}

func TestRepeatAddKeepsEditablePeer(t *testing.T) {
	f := books(t)
	f.insert(&model.AddressBook{UserId: 1, Guid: "book", MaxPeer: 1})
	const add = "/api/ab/peer/add/book"
	done := make(chan *httptest.ResponseRecorder, 4)
	for i := 0; i < cap(done); i++ {
		go func() { done <- f.call("POST", add, `{"id":"a","alias":"created"}`, 1) }()
	}
	for i := 0; i < cap(done); i++ {
		rec := <-done
		if rec.Code != 200 || rec.Body.Len() != 0 {
			t.Error(rec.Body)
		}
	}
	f.success("PUT", "/api/ab/peer/update/book", `{"id":"a","alias":"edited"}`, 1)
	f.success("POST", add, `{"id":"a","alias":"created"}`, 1)
	var peers []model.Peer
	if err := f.engine.Find(&peers); err != nil || len(peers) != 1 || peers[0].Alias != "edited" {
		t.Fatalf("peers %+v, err %v", peers, err)
	}
}

func TestPersonalBookFirstUse(t *testing.T) {
	f := books(t)
	f.insert(&model.AddressBook{Guid: "shared", Name: model.PersonalAddressBookName, Shared: true, UserId: 1})
	done := make(chan *httptest.ResponseRecorder, 5)
	for i := 0; i < cap(done); i++ {
		go func() { done <- f.call("POST", "/api/ab/personal", "", 1) }()
	}
	var first string
	for i := 0; i < cap(done); i++ {
		rec := <-done
		var v struct{ Guid string }
		decodeJSON(t, rec, &v)
		if i == 0 {
			first = v.Guid
		}
		if v.Guid == "" || v.Guid == "shared" || v.Guid != first {
			t.Errorf("personal GUID %q; first %q", v.Guid, first)
		}
	}
}

func TestTagAssignmentsFollowDefinitions(t *testing.T) {
	f := books(t)
	ab := model.AddressBook{UserId: 1, Guid: "book"}
	f.insert(&ab)
	f.insert(&model.AddressBookTag{UserId: 1, AbId: ab.Id, Name: "work"})
	for _, id := range []string{"a", "b"} {
		f.success("POST", "/api/ab/peer/add/book", fmt.Sprintf(`{"id":%q,"tags":["work","keep"]}`, id), 1)
	}
	for _, tc := range []struct{ method, route, body, want string }{{"PUT", "tag/rename", `{"old":"work","new":"office"}`, "office"}, {"DELETE", "tag", `["office"]`, ""}} {
		f.success(tc.method, "/api/ab/"+tc.route+"/book", tc.body, 1)
		var list struct{ Data []struct{ Tags []string } }
		decodeJSON(t, f.call("POST", "/api/ab/peers?ab=book", "", 1), &list)
		for _, peer := range list.Data {
			got := strings.Join(peer.Tags, ",")
			if got != "keep" && tc.want == "" || tc.want != "" && got != tc.want+",keep" {
				t.Errorf("tags %q after %s", got, tc.route)
			}
		}
	}
}
