package app

import (
	"fmt"
	"log"
	"rustdesk-api-server-pro/app/model"
	"rustdesk-api-server-pro/config"
	"rustdesk-api-server-pro/db"
	"time"

	"github.com/go-co-op/gocron/v2"
	"github.com/golang-module/carbon/v2"
)

func StartJobs(cfg *config.ServerConfig) (gocron.Scheduler, error) {
	if cfg.JobsConfig == nil || cfg.JobsConfig.DeviceCheckJob == nil || cfg.JobsConfig.DeviceCheckJob.Duration <= 0 {
		return nil, fmt.Errorf("deviceCheckJob.duration must be positive")
	}
	dbEngine, err := db.NewEngine(cfg.Db)
	if err != nil {
		return nil, err
	}

	s, err := gocron.NewScheduler()
	if err != nil {
		return nil, err
	}
	_, err = s.NewJob(gocron.DurationJob(time.Duration(cfg.JobsConfig.DeviceCheckJob.Duration)*time.Second), gocron.NewTask(func() {
		expired := carbon.Now(cfg.Db.TimeZone).SubSeconds(30).ToDateTimeString()
		_, err := dbEngine.Where("is_online = 1 and updated_at <= ?", expired).Cols("is_online").Update(&model.Device{
			IsOnline: false,
		})
		if err != nil {
			log.Printf("Could not update device presence: %v", err)
		}
	}))
	if err != nil {
		_ = s.Shutdown()
		return nil, fmt.Errorf("register scheduler job: %w", err)
	}

	_, err = s.NewJob(gocron.DurationJob(time.Minute), gocron.NewTask(func() {
		if _, err := dbEngine.Where("expires_at <= ?", time.Now().Unix()).Delete(&model.AuditNonce{}); err != nil {
			log.Printf("Could not remove expired audit nonces: %v", err)
		}
	}))
	if err != nil {
		_ = s.Shutdown()
		return nil, fmt.Errorf("register scheduler job: %w", err)
	}

	s.Start()
	return s, nil
}
