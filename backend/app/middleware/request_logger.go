package middleware

import (
	"github.com/kataras/iris/v12"
	"runtime/debug"
)

// Log only server-defined route templates, including for failed requests.
func RequestLogger() iris.Handler {
	return func(ctx iris.Context) {
		ctx.Next()
		route := "unmatched"
		if matched := ctx.GetCurrentRoute(); matched != nil {
			route = matched.Path()
		}
		ctx.Application().Logger().Infof("%s %s %d", ctx.Method(), route, ctx.GetStatusCode())
	}
}

// Iris' default recovery logger dumps request headers. Stack frames locate the
// failed handler without exposing the request or values in the panic message.
func RecoverRequest(ctx iris.Context) {
	defer func() {
		if recover() != nil {
			ctx.Application().Logger().Errorf("request handler panic\n%s", debug.Stack())
			ctx.StopWithStatus(iris.StatusInternalServerError)
		}
	}()
	ctx.Next()
}
