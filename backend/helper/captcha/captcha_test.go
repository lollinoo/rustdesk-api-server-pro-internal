package captcha

import (
	"github.com/mojocn/base64Captcha"
	"testing"
	"time"
)

func TestChallengeLifetimeAndConsumption(t *testing.T) {
	now := time.Unix(100000, 0)
	s := &challengeStore{Store: base64Captcha.NewMemoryStore(100, time.Hour), now: func() time.Time { return now }}
	for _, tc := range []struct {
		name, answer string
		age          time.Duration
		want         bool
	}{
		{"valid", "aBcD", 0, true}, {"incorrect", "no", 0, false}, {"empty", " ", 0, false}, {"expired", "abcd", 10 * time.Minute, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := s.Set("id", "AbCd"); err != nil {
				t.Fatal(err)
			}
			now = now.Add(tc.age)
			if got := s.Verify("id", tc.answer, true); got != tc.want {
				t.Fatalf("valid = %v", got)
			}
			if s.Verify("id", "abcd", true) {
				t.Fatal("consumed challenge reused")
			}
		})
	}
	if s.Verify("missing", "", true) {
		t.Fatal("missing challenge accepted")
	}
}
