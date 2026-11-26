package api

import (
	"encoding/json"
	"fmt"
)

type AbForm struct {
	Data string `json:"data"`
}

type AbData struct {
	Tags      []string `json:"tags"`
	Peers     []AbPeer `json:"peers"`
	TagColors string   `json:"tag_colors"`
}

type AbPeer struct {
	Id               string         `json:"id"`
	Hash             string         `json:"hash"`
	Username         string         `json:"username"`
	Password         string         `json:"password"`
	Hostname         string         `json:"hostname"`
	Platform         string         `json:"platform"`
	Alias            string         `json:"alias"`
	Note             string         `json:"note"`
	Tags             []string       `json:"tags"`
	ForceAlwaysRelay string         `json:"forceAlwaysRelay"`
	RdpPort          string         `json:"rdpPort"`
	RdpUsername      string         `json:"rdpUsername"`
	LoginName        string         `json:"loginName"`
	SameServer       PeerServerFlag `json:"same_server"`
}

type AbTagForm struct {
	Name  string `json:"name"`
	Color int64  `json:"color"`
}

type AbTagRenameForm struct {
	Old string `json:"old"`
	New string `json:"new"`
}

// PeerServerFlag accepts the current boolean and the legacy string representation.
type PeerServerFlag bool

func (f *PeerServerFlag) UnmarshalJSON(data []byte) error {
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	switch value := value.(type) {
	case nil:
		*f = false
	case bool:
		*f = PeerServerFlag(value)
	case string:
		*f = PeerServerFlag(value != "" && value != "false" && value != "0")
	default:
		return fmt.Errorf("same_server must be a boolean or a string")
	}
	return nil
}
