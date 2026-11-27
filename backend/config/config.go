package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"rustdesk-api-server-pro/util"

	"gopkg.in/yaml.v3"
)

type ReportIdentity struct {
	UUID      string `yaml:"uuid"`
	PublicKey string `yaml:"publicKey"`
}

type ServerConfig struct {
	DeviceReports map[string]ReportIdentity `yaml:"deviceReports,omitempty"`
	DebugMode     bool                      `yaml:"debugMode"`
	Db            *DbConfig                 `yaml:"db"`
	SignKey       string                    `yaml:"signKey"`
	HttpConfig    *HttpConfig               `yaml:"httpConfig"`
	SmtpConfig    *SmtpConfig               `yaml:"smtpConfig"`
	JobsConfig    *JobsConfig               `yaml:"jobsConfig"`
}

type DbConfig struct {
	Driver   string `yaml:"driver"`
	Dsn      string `yaml:"dsn"`
	TimeZone string `yaml:"timeZone"`
	ShowSql  bool   `yaml:"showSql"`
}

type HttpConfig struct {
	PrintRequestLog bool   `yaml:"printRequestLog"`
	Port            string `yaml:"port"`
	StaticDir       string `yaml:"staticdir"`
}

type SmtpConfig struct {
	Host       string `yaml:"host"`
	Port       int    `yaml:"port"`
	Username   string `yaml:"username"`
	Password   string `yaml:"password"`
	Encryption string `yaml:"encryption"` // none ssl/tls starttls
	From       string `yaml:"from"`
}

type DeviceCheckJob struct {
	Duration int `yaml:"duration"`
}

type JobsConfig struct {
	DeviceCheckJob *DeviceCheckJob `yaml:"deviceCheckJob"`
}

func GetDefaultServerConfig() *ServerConfig {
	return &ServerConfig{
		DebugMode: false,
		Db: &DbConfig{
			Driver:   "sqlite",
			Dsn:      "./server.db",
			ShowSql:  false,
			TimeZone: "Asia/Shanghai",
		},
		HttpConfig: &HttpConfig{
			Port: ":8080",
		},
		SignKey: util.RandomString(32),
		JobsConfig: &JobsConfig{
			DeviceCheckJob: &DeviceCheckJob{
				Duration: 30,
			},
		},
	}
}

func GetServerConfig() (*ServerConfig, error) {
	return loadConfig("server.yaml")
}

func loadConfig(name string) (*ServerConfig, error) {
	cfg := GetDefaultServerConfig()
	data, err := os.ReadFile(name)
	if errors.Is(err, os.ErrNotExist) {
		// Publish a complete private file atomically, including during concurrent startup.
		file, err := os.CreateTemp(filepath.Dir(name), ".server-*.yaml")
		if err != nil {
			return nil, err
		}
		defer os.Remove(file.Name())
		data, err = yaml.Marshal(cfg)
		if err == nil {
			_, err = file.Write(data)
		}
		closeErr := file.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
		if err = os.Link(file.Name(), name); err == nil {
			return cfg, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		data, err = os.ReadFile(name)
		if err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	cfg.SignKey = ""
	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil {
		return nil, fmt.Errorf("decode %s: %w", name, err)
	}
	if len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s must contain a configuration mapping", name)
	}
	if err := document.Decode(cfg); err != nil {
		return nil, fmt.Errorf("decode %s: %w", name, err)
	}
	if cfg.Db == nil || cfg.Db.Driver == "" || cfg.Db.Dsn == "" || cfg.HttpConfig == nil || cfg.HttpConfig.Port == "" || cfg.JobsConfig == nil || cfg.JobsConfig.DeviceCheckJob == nil {
		return nil, fmt.Errorf("%s requires a database, HTTP listener and presence job", name)
	}
	return cfg, nil
}
