package model

import "time"

type Peer struct {
	Id               int       `xorm:"'id' int notnull pk autoincr"`
	UserId           int       `xorm:"'user_id' int unique(book_peer)"`
	AbId             int       `xorm:"'ab_id' int unique(book_peer)"`
	RustdeskId       string    `xorm:"'rustdesk_id' varchar(255) unique(book_peer)"`
	Hash             string    `xorm:"'hash' varchar(255)"`
	Username         string    `xorm:"'username' varchar(255)"`
	Password         string    `xorm:"'password' varchar(255)"`
	Hostname         string    `xorm:"'hostname' varchar(255)"`
	Platform         string    `xorm:"'platform' varchar(255)"`
	Alias            string    `xorm:"'alias' varchar(255)"`
	Note             string    `xorm:"'note' text"`
	Tags             string    `xorm:"'tags' text"`
	ForceAlwaysRelay bool      `xorm:"'forceAlwaysRelay' tinyint"`
	RdpPort          string    `xorm:"'rdpPort' varchar(5)"`
	RdpUsername      string    `xorm:"'rdpUsername' varchar(100)"`
	LoginName        string    `xorm:"'loginName' varchar(100)"`
	SameServer       bool      `xorm:"'sameServer' tinyint"`
	CreatedAt        time.Time `xorm:"'created_at' datetime created"`
	UpdatedAt        time.Time `xorm:"'updated_at' datetime updated"`
}

func (m *Peer) TableName() string {
	return "peer"
}
