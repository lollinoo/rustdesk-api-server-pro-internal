package model

import "time"

type Audit struct {
	ReportVerified bool      `xorm:"'report_verified' notnull default 0"`
	Id             int       `xorm:"'id' int notnull pk autoincr"`
	ConnId         int       `xorm:"'conn_id' int"`
	RustdeskId     string    `xorm:"'rustdesk_id' varchar(100)"`
	IP             string    `xorm:"'ip' varchar(45)"`
	SessionId      string    `xorm:"'session_id' varchar(50)"`
	Peer           string    `xorm:"'peer' text"`
	Uuid           string    `xorm:"'uuid' varchar(255)"`
	Note           string    `xorm:"'note' text"`
	Type           int       `xorm:"'type' tinyint"`
	Guid           string    `xorm:"'guid' varchar(36) index"`
	NoteTokenId    int       `xorm:"'note_token_id' int"`
	PrimaryAuth    int       `xorm:"'primary_auth' tinyint"`
	TwoFactor      int       `xorm:"'two_factor' tinyint"`
	ConnAuditRef   string    `xorm:"'conn_audit_ref' text"`
	ClosedAt       time.Time `xorm:"'closed_at' datetime"`
	CreatedAt      time.Time `xorm:"'created_at' datetime created"`
	UpdatedAt      time.Time `xorm:"'updated_at' datetime updated"`
}

func (m *Audit) TableName() string {
	return "audit"
}
