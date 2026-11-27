package app

import (
	"fmt"
	"os"
	"path/filepath"
	"rustdesk-api-server-pro/app/middleware"
	"rustdesk-api-server-pro/config"
	"rustdesk-api-server-pro/db"

	"github.com/google/uuid"
	"github.com/kataras/iris/v12"
	"github.com/kataras/iris/v12/middleware/cors"
	"github.com/kataras/iris/v12/middleware/requestid"
)

func newApp(cfg *config.ServerConfig) (*iris.Application, error) {
	app := iris.New()
	app.UseRouter(requestid.New(func(ctx iris.Context) string {
		id := uuid.NewString()
		ctx.Header("X-Request-ID", id)
		return id
	}), middleware.RecoverRequest)
	app.UseRouter(cors.New().ExtractOriginFunc(cors.DefaultOriginExtractor).ReferrerPolicy(cors.NoReferrerWhenDowngrade).AllowOriginFunc(cors.AllowAnyOrigin).Handler())

	dbEngine, err := db.NewEngine(cfg.Db)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	app.RegisterDependency(dbEngine, cfg)

	app.Use(iris.Compression)
	if cfg.HttpConfig.PrintRequestLog {
		app.UseRouter(middleware.RequestLogger())
	}

	SetRoute(app, cfg)

	staticDir := cfg.HttpConfig.StaticDir
	if staticDir == "" {
		exe, err := os.Executable()
		if err != nil {
			return nil, fmt.Errorf("locate packaged web assets: %w", err)
		}
		staticDir = filepath.Join(filepath.Dir(exe), "dist")
	}
	app.HandleDir("/", iris.Dir(staticDir))

	return app, nil
}

func StartServer() (bool, error) {
	cfg, err := config.GetServerConfig()
	if err != nil {
		return false, err
	}

	app, err := newApp(cfg)
	if err != nil {
		return false, err
	}

	scheduler, err := StartJobs(cfg)
	if err != nil {
		return false, err
	}
	defer scheduler.Shutdown()
	err = app.Listen(cfg.HttpConfig.Port, iris.WithoutBodyConsumptionOnUnmarshal)
	if err != nil {
		return false, err
	}

	return true, nil
}
