package middleware

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/kataras/iris/v12"
	"rustdesk-api-server-pro/config"
)

// DeviceReports authenticates the exact request payload using the key the operator
// registered for this device. Login tokens identify user sessions, not devices.
func DeviceReports(cfg *config.ServerConfig) iris.Handler {
	return func(ctx iris.Context) {
		stamp := ctx.GetHeader("X-Report-Time")
		seconds, err := strconv.ParseInt(stamp, 10, 64)
		now := time.Now().Unix()
		signature, sigErr := base64.StdEncoding.DecodeString(ctx.GetHeader("X-Report-Signature"))
		if err != nil || seconds < now-120 || seconds > now+120 || sigErr != nil || len(signature) != ed25519.SignatureSize {
			ctx.StopWithStatus(iris.StatusUnauthorized)
			return
		}

		const maxBody = 1 << 20
		body, err := io.ReadAll(io.LimitReader(ctx.Request().Body, maxBody+1))
		if err != nil || len(body) > maxBody {
			ctx.StopWithStatus(iris.StatusRequestEntityTooLarge)
			return
		}
		var identity struct {
			ID   string `json:"id"`
			UUID string `json:"uuid"`
		}
		if json.Unmarshal(body, &identity) != nil || identity.ID == "" || identity.UUID == "" {
			ctx.StopWithStatus(iris.StatusBadRequest)
			return
		}
		registered, ok := cfg.DeviceReports[identity.ID]
		key, err := base64.StdEncoding.DecodeString(registered.PublicKey)
		if !ok || identity.UUID != registered.UUID || err != nil || len(key) != ed25519.PublicKeySize {
			ctx.StopWithStatus(iris.StatusUnauthorized)
			return
		}
		msg := fmt.Sprintf("rustdesk-report-v1\n%s\n%s\n%s\n%x", ctx.Method(), ctx.Request().URL.EscapedPath(), stamp, sha256.Sum256(body))
		if !ed25519.Verify(key, []byte(msg), signature) {
			ctx.StopWithStatus(iris.StatusUnauthorized)
			return
		}
		ctx.Request().Body = io.NopCloser(bytes.NewReader(body))
		ctx.Next()
	}
}
