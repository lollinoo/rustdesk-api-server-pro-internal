package e2e

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"rustdesk-api-server-pro/app"
	"rustdesk-api-server-pro/app/model"
	"rustdesk-api-server-pro/config"

	"github.com/kataras/iris/v12"
	"github.com/pquerna/otp/totp"
	"golang.org/x/crypto/bcrypt"
	"xorm.io/xorm"
)

func TestRustDeskClientHTTP(t *testing.T) {
	engine, err := xorm.NewEngine("sqlite", filepath.Join(t.TempDir(), "rustdesk.db"))
	if err != nil {
		t.Fatal(err)
	}
	engine.DatabaseTZ = time.FixedZone("test-db", -8*60*60)
	t.Cleanup(func() { _ = engine.Close() })
	if err := engine.Sync(new(model.Device), new(model.User), new(model.AuthToken), new(model.AddressBook), new(model.AddressBookGrant),
		new(model.Peer), new(model.AddressBookTag), new(model.Tags), new(model.Audit), new(model.FileTransfer),
		new(model.AuditNonce), new(model.AuditAlarm), new(model.VerifyCode)); err != nil {
		t.Fatal(err)
	}

	application := iris.New()
	cfg := config.GetDefaultServerConfig()
	privateKeys := map[string]ed25519.PrivateKey{}
	cfg.DeviceReports = map[string]config.ReportIdentity{}
	for id, uuid := range map[string]string{"100200300": "device-uuid", "200300400": "other-device"} {
		pub, priv, err := ed25519.GenerateKey(nil)
		if err != nil {
			t.Fatal(err)
		}
		cfg.DeviceReports[id] = config.ReportIdentity{UUID: uuid, PublicKey: base64.StdEncoding.EncodeToString(pub)}
		privateKeys[id] = priv
	}
	application.RegisterDependency(engine, cfg)
	app.SetRoute(application, cfg)
	if err := application.Build(); err != nil {
		t.Fatal(err)
	}
	request := func(t *testing.T, method, path, token, body string, code int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if key, ok := privateKeys[token]; ok {
			stamp := strconv.FormatInt(time.Now().Unix(), 10)
			msg := fmt.Sprintf("rustdesk-report-v1\n%s\n%s\n%s\n%x", method, path, stamp, sha256.Sum256([]byte(body)))
			req.Header.Set("X-Report-Time", stamp)
			req.Header.Set("X-Report-Signature", base64.StdEncoding.EncodeToString(ed25519.Sign(key, []byte(msg))))
		} else if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		application.ServeHTTP(rec, req)
		if rec.Code != code {
			t.Fatalf("%s %s: status %d, want %d, body %q", method, path, rec.Code, code, rec.Body.String())
		}
		return rec
	}
	insert := func(rows ...any) {
		t.Helper()
		if _, err := engine.Insert(rows...); err != nil {
			t.Fatal(err)
		}
	}
	password, err := bcrypt.GenerateFromPassword([]byte("test-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	insert(&model.User{Id: 1, Username: "operator", Name: "Operator", Status: 1, Password: string(password)},
		&model.User{Id: 2, Username: "other", Name: "Other", Status: 1})
	insert(&model.AuthToken{UserId: 1, RustdeskId: "123456789", Uuid: "operator-uuid", Status: 1, Token: "operator-token", Expired: time.Now().Add(time.Hour)},
		&model.AuthToken{UserId: 2, RustdeskId: "123456789", Uuid: "other-uuid", Status: 1, Token: "other-token", Expired: time.Now().Add(time.Hour)},
		&model.AuthToken{UserId: 2, RustdeskId: "000100200", Uuid: "third-uuid", Status: 1, Token: "third-token", Expired: time.Now().Add(time.Hour)})

	t.Run("no configured OIDC providers", func(t *testing.T) {
		rec := request(t, http.MethodGet, "/api/login-options", "", "", http.StatusOK)
		var providers []string
		decodeJSON(t, rec, &providers)
		if providers == nil || len(providers) != 0 {
			t.Fatalf("expected an empty JSON array, got %s", rec.Body)
		}
	})

	t.Run("account login and refresh", func(t *testing.T) {
		// Flutter sends the JSON login body without an application/json header.
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(
			`{"username":"operator","password":"test-password","id":"100200303","uuid":"fixture","type":"account","deviceInfo":{"os":"Linux","type":"desktop","name":"fixture"},"autoLogin":true}`))
		req.Header.Set("Content-Type", "text/plain; charset=utf-8")
		application.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("login returned %d: %s", rec.Code, rec.Body)
		}
		var login struct {
			Token string `json:"access_token"`
			Type  string `json:"type"`
			User  struct {
				Name        string `json:"name"`
				DisplayName string `json:"display_name"`
			} `json:"user"`
		}
		decodeJSON(t, rec, &login)
		if login.Type != "access_token" || login.Token == "" || login.User.Name != "operator" || login.User.DisplayName != "Operator" {
			t.Fatalf("unexpected login response %s", rec.Body)
		}
		rec = request(t, http.MethodPost, "/api/currentUser", login.Token, `{"id":"100200303","uuid":"fixture"}`, http.StatusOK)
		var user struct {
			Name        string `json:"name"`
			DisplayName string `json:"display_name"`
		}
		decodeJSON(t, rec, &user)
		if user != login.User {
			t.Fatalf("current user differs from login: %s", rec.Body)
		}
	})

	t.Run("account TOTP challenge", func(t *testing.T) {
		const secret = "JBSWY3DPEHPK3PXP"
		insert(&model.User{Username: "with-totp", Password: string(password), Status: 1,
			LoginVerify: model.LOGIN_TFA_CHECK, TwoFactorAuthSecret: secret})
		rec := request(t, http.MethodPost, "/api/login", "",
			`{"username":"with-totp","password":"test-password","id":"100200305","uuid":"totp-fixture","type":"account"}`, http.StatusOK)
		var challenge struct {
			Type    string `json:"type"`
			TfaType string `json:"tfa_type"`
			Secret  string `json:"secret"`
		}
		decodeJSON(t, rec, &challenge)
		if challenge.Type != "email_check" || challenge.TfaType != "tfa_check" || challenge.Secret == "" {
			t.Fatalf("unexpected challenge %s", rec.Body)
		}
		code, err := totp.GenerateCode(secret, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		rec = request(t, http.MethodPost, "/api/login", "",
			`{"id":"100200305","uuid":"totp-fixture","type":"email_code","secret":"`+
				challenge.Secret+`","verificationCode":"`+code+`","tfaCode":"`+code+`"}`, http.StatusOK)
		var result struct {
			AccessToken string `json:"access_token"`
		}
		decodeJSON(t, rec, &result)
		if result.AccessToken == "" {
			t.Fatalf("valid TOTP returned no token: %s", rec.Body)
		}
	})

	t.Run("device heartbeat and sysinfo", func(t *testing.T) {
		for _, route := range []string{"/api/heartbeat", "/api/sysinfo", "/api/audit/conn", "/api/audit/file", "/api/audit/alarm"} {
			const report = `{"id":"100200300","uuid":"device-uuid"}`
			request(t, http.MethodPost, route, "", report, http.StatusUnauthorized)
			request(t, http.MethodPost, route, "200300400", report, http.StatusUnauthorized)
		}
		insert(&model.Device{RustdeskId: "200300400", Uuid: "previous-device", Hostname: "existing"})
		for _, path := range []string{"/api/heartbeat", "/api/sysinfo"} {
			request(t, http.MethodPost, path, "200300400", `{"id":"200300400","uuid":"other-device","hostname":"replacement","conns":[1]}`, http.StatusConflict)
		}
		var retained model.Device
		if found, err := engine.Where("rustdesk_id = ?", "200300400").Get(&retained); err != nil || !found || retained.Hostname != "existing" || retained.Uuid != "previous-device" || retained.IsOnline {
			t.Fatalf("existing device changed: %+v (%v)", retained, err)
		}
		for _, tc := range []struct {
			version string
			wireVer string
			mode    bool
		}{
			{"1.4.5", "1004050", false},
			{"1.4.6", "1004060", true},
			{"1.5.3", "1005030", true},
		} {
			rec := request(t, http.MethodPost, "/api/heartbeat", "100200300",
				`{"id":"100200300","uuid":"device-uuid","modified_at":0,"conns":[42],"ver":`+tc.wireVer+`}`, http.StatusOK)
			var reply struct {
				ModifiedAt int64 `json:"modified_at"`
				Strategy   struct {
					TranslateMode bool `json:"translate_mode"`
				} `json:"strategy"`
			}
			decodeJSON(t, rec, &reply)
			if reply.ModifiedAt == 0 || reply.Strategy.TranslateMode != tc.mode {
				t.Errorf("RustDesk %s: unexpected heartbeat %s", tc.version, rec.Body)
			}
		}
		rec := request(t, http.MethodPost, "/api/sysinfo", "100200300",
			`{"id":"100200300","uuid":"device-uuid","version":"1.5.3","hostname":"desk","memory":"16GB","os":"Linux","cpu":"4/4 cores"}`, http.StatusOK)
		if rec.Body.String() != "SYSINFO_UPDATED" {
			t.Fatal(rec.Body.String())
		}
		var device model.Device
		found, err := engine.Where("rustdesk_id = ?", "100200300").Get(&device)
		if err != nil || !found || device.Version != "1.5.3" || device.Conns != 1 || !device.IsOnline {
			t.Fatalf("unexpected device %+v, found %v, err %v", device, found, err)
		}
	})

	t.Run("personal address book", func(t *testing.T) {
		const token = "operator-token"
		rec := request(t, http.MethodPost, "/api/ab/personal", token, "", http.StatusOK)
		var book struct{ GUID string }
		decodeJSON(t, rec, &book)
		if book.GUID == "" {
			t.Fatalf("missing guid in %s", rec.Body)
		}
		add := "/api/ab/peer/add/" + book.GUID
		for _, body := range []string{
			`{"id":"100200300","hash":"saved-hash","note":"first note","same_server":false,"forceAlwaysRelay":"true"}`,
			`{"id":"100200301","same_server":"true","tags":["work"]}`,
		} {
			rec = request(t, http.MethodPost, add, token, body, http.StatusOK)
			if rec.Body.Len() != 0 {
				t.Fatal(rec.Body.String())
			}
		}
		request(t, http.MethodPost, add, "other-token", `{"id":"100200302"}`, http.StatusNotFound)
		update := "/api/ab/peer/update/" + book.GUID
		rec = request(t, http.MethodPut, update, token,
			`{"id":"100200300","note":"updated note","username":"local","hostname":"desk","platform":"Linux"}`, http.StatusOK)
		if rec.Body.Len() != 0 {
			t.Fatal(rec.Body.String())
		}
		rec = request(t, http.MethodPost, "/api/ab/peers?ab="+book.GUID, token, "", http.StatusOK)
		var list struct {
			Data []struct {
				ID               string   `json:"id"`
				Hash             string   `json:"hash"`
				Note             string   `json:"note"`
				Username         string   `json:"username"`
				Tags             []string `json:"tags"`
				SameServer       bool     `json:"same_server"`
				ForceAlwaysRelay string   `json:"forceAlwaysRelay"`
			} `json:"data"`
		}
		decodeJSON(t, rec, &list)
		if len(list.Data) != 2 || list.Data[0].Hash != "saved-hash" || list.Data[0].Note != "updated note" ||
			list.Data[0].Username != "local" || list.Data[0].SameServer || list.Data[0].Tags == nil ||
			list.Data[0].ForceAlwaysRelay != "true" || !list.Data[1].SameServer {
			t.Fatalf("unexpected address book %s", rec.Body)
		}
	})

	t.Run("legacy Sciter address book", func(t *testing.T) {
		const token = "operator-token"
		book := model.AddressBook{UserId: 1, Guid: "sciter-isolation-fixture"}
		insert(&book)
		insert(&model.Peer{UserId: 1, AbId: book.Id, RustdeskId: "100200398"})
		rec := request(t, http.MethodPost, "/api/ab", token,
			`{"data":"{\"tags\":[],\"peers\":[{\"id\":\"100200399\"}],\"tag_colors\":\"{}\"}"}`, http.StatusOK)
		if rec.Body.Len() != 0 {
			t.Fatal(rec.Body.String())
		}
		rec = request(t, http.MethodPost, "/api/ab/get", token, "{}", http.StatusOK)
		var result struct{ Data string }
		decodeJSON(t, rec, &result)
		if !strings.Contains(result.Data, "100200399") {
			t.Fatalf("missing legacy peer in %s", rec.Body)
		}
		rec = request(t, http.MethodPost, "/api/ab", token,
			`{"data":"{\"tags\":[],\"peers\":[]}"}`, http.StatusOK)
		if rec.Body.Len() != 0 {
			t.Fatal(rec.Body.String())
		}
		n, err := engine.Where("user_id = 1 AND ab_id = ?", book.Id).Count(&model.Peer{})
		if err != nil || n != 1 {
			t.Fatalf("legacy update changed the personal address book: %d peers, error %v", n, err)
		}
	})

	t.Run("retryable connection and file audit", func(t *testing.T) {
		const device = `"id":"100200300","uuid":"device-uuid","conn_id":42`
		const sessionID = "17409556129324805845"
		newAudit := `{` + device + `,"action":"new","session_id":0,"ip":"2001:db8::1234:5678","nonce":"7a759590-626c-40ee-a919-d8aec6d53e9a"}`
		fileAudit := `{` + device + `,"peer_id":"123456789","type":1,"path":"/example","info":"{}","nonce":"6e2538ed-9d34-44d4-8dc2-ee17c16c59d1"}`
		alarmAudit := `{` + device + `,"typ":9,"info":"{}","conn_audit_ref":"reference","nonce":"ef0d6e8a-86e3-4fd3-8cab-08f32e22e0cf"}`
		peerAudit := `{` + device + `,"peer":["123456789","Operator"],"session_id":` + sessionID + `,"type":0,"primary_auth":2,"two_factor":1,"nonce":"2ccec68f-f7d4-46b5-ac67-901dc443236f"}`
		request(t, http.MethodPost, "/api/audit/conn", "100200300", peerAudit, http.StatusInternalServerError)
		for _, event := range []struct{ path, body string }{
			{"/api/audit/conn", newAudit},
			{"/api/audit/file", fileAudit},
			{"/api/audit/alarm", alarmAudit},
		} {
			for i := 0; i < 2; i++ {
				rec := request(t, http.MethodPost, event.path, "100200300", event.body, http.StatusOK)
				if rec.Body.Len() != 0 {
					t.Fatal(rec.Body.String())
				}
			}
		}
		request(t, http.MethodPost, "/api/audit/conn", "200300400",
			`{"nonce":"79cd4aeb-10b4-4d22-b5bd-07f7f612a04c","id":"200300400","uuid":"other-device","conn_id":42,"action":"new","session_id":0,"ip":"127.0.0.1"}`,
			http.StatusOK)
		request(t, http.MethodPost, "/api/audit/conn", "100200300", peerAudit, http.StatusOK)
		otherPeer := strings.NewReplacer("100200300", "200300400", "device-uuid", "other-device").Replace(peerAudit)
		request(t, http.MethodPost, "/api/audit/conn", "200300400", otherPeer, http.StatusOK)
		const active = "/api/audit/conn/active?id=100200300&session_id=" + sessionID + "&conn_type=0"
		var guid string
		decodeJSON(t, request(t, http.MethodGet, active, "operator-token", "", http.StatusOK), &guid)
		if guid == "" {
			t.Fatal("active audit GUID is unavailable")
		}
		var restrictedGUID string
		decodeJSON(t, request(t, http.MethodGet, active, "third-token", "", http.StatusOK), &restrictedGUID)
		if restrictedGUID != "" {
			t.Fatal("unrelated device can read the audit GUID")
		}
		request(t, http.MethodPost, "/api/audit/conn", "100200300",
			`{`+device+`,"nonce":"13df8d23-aa8b-42b3-b5e5-efa99b433365","action":"close","session_id":`+sessionID+`}`, http.StatusOK)
		request(t, http.MethodPost, "/api/audit/conn", "100200300",
			`{`+device+`,"session_id":`+sessionID+`,"note":"follow-up"}`, http.StatusGone)

		note := `{"guid":"` + guid + `","note":"updated after close"}`
		request(t, http.MethodPut, "/api/audit", "third-token", note, http.StatusNotFound)
		request(t, http.MethodPut, "/api/audit", "other-token", note, http.StatusNotFound)
		request(t, http.MethodPut, "/api/audit", "operator-token", note, http.StatusOK)

		var audits []model.Audit
		if err := engine.Asc("id").Find(&audits); err != nil {
			t.Fatal(err)
		}
		if len(audits) != 2 || !audits[0].ReportVerified || !audits[1].ReportVerified || audits[0].ClosedAt.IsZero() || !audits[1].ClosedAt.IsZero() ||
			audits[1].SessionId != sessionID || audits[1].Note != "" || audits[0].SessionId != sessionID || audits[0].Note != "updated after close" ||
			audits[0].PrimaryAuth != 2 || audits[0].TwoFactor != 1 {
			t.Fatalf("unexpected connection audit %+v", audits)
		}
		var files []model.FileTransfer
		if err := engine.Find(&files); err != nil {
			t.Fatal(err)
		}
		if len(files) != 1 || !files[0].ReportVerified || files[0].Uuid != "device-uuid" || files[0].ConnId != 42 {
			t.Fatalf("unexpected file audit %+v", files)
		}
		var alarms []model.AuditAlarm
		if err := engine.Find(&alarms); err != nil {
			t.Fatal(err)
		}
		if len(alarms) != 1 || !alarms[0].ReportVerified || alarms[0].Type != 9 || alarms[0].ConnAuditRef != "reference" {
			t.Fatalf("unexpected alarm audit %+v", alarms)
		}
	})

	t.Run("accessible users and logout", func(t *testing.T) {
		rec := request(t, http.MethodGet, "/api/users?accessible=&status=1", "operator-token", "", http.StatusOK)
		var list struct {
			Data []struct{ Name, DisplayName string }
		}
		decodeJSON(t, rec, &list)
		if len(list.Data) != 1 || list.Data[0].Name != "operator" {
			t.Fatalf("unexpected accessible users %s", rec.Body)
		}
		request(t, http.MethodPost, "/api/logout", "operator-token",
			`{"id":"123456789","uuid":"operator-uuid"}`, http.StatusOK)
		request(t, http.MethodPost, "/api/currentUser", "operator-token", "{}", http.StatusUnauthorized)
		request(t, http.MethodPost, "/api/currentUser", "other-token", "{}", http.StatusOK)
	})
}

func decodeJSON(t *testing.T, response *httptest.ResponseRecorder, target any) {
	t.Helper()
	if err := json.Unmarshal(response.Body.Bytes(), target); err != nil {
		t.Fatalf("invalid response %q: %v", response.Body, err)
	}
}
