package model

import "time"

type AuditAlarm struct {
	ReportVerified bool      `xorm:"'report_verified' notnull default 0"`
	Id             int       `xorm:"'id' int notnull pk autoincr"`
	RustdeskId     string    `xorm:"'rustdesk_id' varchar(100)"`
	Uuid           string    `xorm:"'uuid' varchar(255)"`
	ConnId         int       `xorm:"'conn_id' int"`
	Type           int       `xorm:"'type' tinyint"`
	Info           string    `xorm:"'info' text"`
	ConnAuditRef   string    `xorm:"'conn_audit_ref' text"`
	CreatedAt      time.Time `xorm:"'created_at' datetime created"`
}

type AuditNonce struct {
	Key       string `xorm:"'nonce_key' varchar(64) pk"`
	ExpiresAt int64  `xorm:"'expires_at' bigint index"`
}
