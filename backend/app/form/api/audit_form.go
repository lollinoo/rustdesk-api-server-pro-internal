package api

import "encoding/json"

type AuditEvent struct {
	ConnId int    `json:"conn_id"`
	Id     string `json:"id"`
	Uuid   string `json:"uuid"`
	Nonce  string `json:"nonce"`
}

type AuditForm struct {
	AuditEvent
	Action       string      `json:"action"`
	IP           string      `json:"ip"`
	SessionId    json.Number `json:"session_id"`
	Note         *string     `json:"note"`
	Peer         []string    `json:"peer"`
	Type         int         `json:"type"`
	PrimaryAuth  int         `json:"primary_auth"`
	TwoFactor    int         `json:"two_factor"`
	ConnAuditRef string      `json:"conn_audit_ref"`
}

type FileAuditForm struct {
	AuditEvent
	Info   string `json:"info"`
	IsFile bool   `json:"is_file"`
	Path   string `json:"path"`
	PeerId string `json:"peer_id"`
	Type   int    `json:"type"`
}

type AlarmAuditForm struct {
	AuditEvent
	Type         int    `json:"typ"`
	Info         string `json:"info"`
	ConnAuditRef string `json:"conn_audit_ref"`
}
