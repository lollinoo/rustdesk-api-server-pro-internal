package captcha

import (
	"strconv"
	"strings"
	"time"

	"github.com/mojocn/base64Captcha"
)

// The underlying store periodically collects old entries. Enforce the deadline
// at verification as well, including when no further captchas were generated.
type challengeStore struct {
	base64Captcha.Store
	now func() time.Time
}

func (s *challengeStore) Set(id, answer string) error {
	expiry := s.now().Add(10 * time.Minute).Unix()
	return s.Store.Set(id, strconv.FormatInt(expiry, 10)+" "+answer)
}

func (s *challengeStore) Verify(id, answer string, clear bool) bool {
	expiry, want, ok := strings.Cut(s.Get(id, clear), " ")
	deadline, err := strconv.ParseInt(expiry, 10, 64)
	answer = strings.TrimSpace(answer)
	return ok && err == nil && s.now().Unix() < deadline && want != "" && answer != "" && strings.EqualFold(want, answer)
}

var store = &challengeStore{Store: base64Captcha.DefaultMemStore, now: time.Now}

func VerifyCode(id, answer string) bool {
	return id != "" && store.Verify(id, answer, true)
}

func CreateCaptcha() (string, string) {
	var driverString base64Captcha.DriverString
	driverString.Source = "1234567890QWERTYUPLKJHGFDSAZXCVBNMqwertyupkjhgfdsazxcvbnm"
	driverString.Width = 120
	driverString.Height = 50
	driverString.NoiseCount = 0
	driverString.Length = 4
	driverString.Fonts = []string{"RitaSmith.ttf", "actionj.ttf", "chromohv.ttf"}
	driver := driverString.ConvertFonts()
	c := base64Captcha.NewCaptcha(driver, store)
	id, b64s, _, err := c.Generate()
	if err != nil {
		return "", ""
	}
	return id, b64s
}
