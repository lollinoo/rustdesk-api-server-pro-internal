package config

import (
	"net/url"
	"strings"
)

// ConnectionString configures lock waiting on each SQLite connection, including
// the readers used by authentication before address-book writes start.
func (cfg *DbConfig) ConnectionString() string {
	if cfg.Driver != "sqlite" || cfg.Dsn == "" {
		return cfg.Dsn
	}
	_, query, hasQuery := strings.Cut(cfg.Dsn, "?")
	params, _ := url.ParseQuery(query)
	for _, pragma := range params["_pragma"] {
		name, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(pragma)), "(")
		name, _, _ = strings.Cut(name, "=")
		if strings.TrimSpace(name) == "busy_timeout" {
			return cfg.Dsn
		}
	}
	separator := "?"
	if hasQuery {
		separator = "&"
	}
	return cfg.Dsn + separator + "_pragma=busy_timeout(5000)"
}
