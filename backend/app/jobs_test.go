package app

import (
	"rustdesk-api-server-pro/config"
	"testing"
)

func TestPresenceJobRejectsInvalidIntervals(t *testing.T) {
	cfg := config.GetDefaultServerConfig()
	for _, n := range []int{0, -1} {
		cfg.JobsConfig.DeviceCheckJob.Duration = n
		if s, err := StartJobs(cfg); s != nil || err == nil {
			t.Fatalf("interval %d accepted", n)
		}
	}
}
