package middleware

import (
	"bytes"
	"github.com/kataras/iris/v12"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestDiagnosticsExcludeCredentials(t *testing.T) {
	app := iris.New()
	var logs bytes.Buffer
	app.Logger().SetOutput(&logs)
	app.UseRouter(RecoverRequest, RequestLogger())
	app.Post("/normal/{id:string}", func(c iris.Context) { c.StatusCode(204) })
	app.Post("/panic", func(c iris.Context) { panic("synthetic-panic-secret") })
	if err := app.Build(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/normal/synthetic-id-secret", "/missing/synthetic-path-secret", "/panic"} {
		req := httptest.NewRequest("POST", path+"?q=synthetic-query-secret", strings.NewReader("synthetic-body-secret"))
		req.Header.Set("Authorization", "Bearer synthetic-bearer-secret")
		app.ServeHTTP(httptest.NewRecorder(), req)
	}
	if strings.Contains(logs.String(), "synthetic-") || !strings.Contains(logs.String(), "/normal/{id:string}") || !strings.Contains(logs.String(), "404") || !strings.Contains(logs.String(), "request handler panic") {
		t.Fatalf("unexpected diagnostic output: %s", logs.String())
	}
}
