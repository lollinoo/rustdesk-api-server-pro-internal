package api

import (
	"encoding/json"
	"errors"
	"rustdesk-api-server-pro/app/form/api"
	"rustdesk-api-server-pro/app/model"
	"rustdesk-api-server-pro/db"
	"time"

	"github.com/kataras/iris/v12"
	"github.com/kataras/iris/v12/mvc"
	"xorm.io/xorm"
)

type AddressBookPeerController struct {
	basicController
}

func (c *AddressBookPeerController) BeforeActivation(b mvc.BeforeActivation) {
	b.Handle("POST", "ab/peer/add/{guid:string}", "HandleAbPeerAdd")
	b.Handle("PUT", "ab/peer/update/{guid:string}", "HandleAbPeerUpdate")
	b.Handle("DELETE", "ab/peer/{guid:string}", "HandleAbPeerDelete")
}

func (c *AddressBookPeerController) PostAbPeers() mvc.Result {
	current := c.Ctx.URLParamIntDefault("current", 1)
	pageSize := c.Ctx.URLParamIntDefault("pageSize", 10)
	abGuid := c.Ctx.URLParamDefault("ab", "")

	ab, failure := c.book(abGuid, readBook)
	if failure != nil {
		return failure
	}
	query := func() *xorm.Session {
		return c.Db.Table(&model.Peer{}).Where("user_id = ? and ab_id = ?", ab.UserId, ab.Id).Asc("id")
	}

	pagination := db.NewPagination(current, pageSize)
	peerList := make([]model.Peer, 0)
	err := pagination.Paginate(query, &model.Peer{}, &peerList)
	if err != nil {
		return mvc.Response{
			Object: iris.Map{
				"error": err.Error(),
			},
		}
	}
	data := make([]iris.Map, 0)
	for _, peer := range peerList {
		forceAlwaysRelay := "false"
		if peer.ForceAlwaysRelay {
			forceAlwaysRelay = "true"
		}

		var peerTags []string
		if err := json.Unmarshal([]byte(peer.Tags), &peerTags); err != nil || peerTags == nil {
			peerTags = []string{}
		}

		data = append(data, iris.Map{
			"id":               peer.RustdeskId,
			"hash":             peer.Hash,
			"password":         peer.Password,
			"username":         peer.Username,
			"hostname":         peer.Hostname,
			"platform":         peer.Platform,
			"alias":            peer.Alias,
			"note":             peer.Note,
			"tags":             peerTags,
			"forceAlwaysRelay": forceAlwaysRelay,
			"rdpPort":          peer.RdpPort,
			"rdpUsername":      peer.RdpUsername,
			"loginName":        peer.LoginName,
			"same_server":      peer.SameServer,
		})
	}

	return mvc.Response{
		Object: iris.Map{
			"total": pagination.TotalCount,
			"data":  data,
		},
	}
}

func (c *AddressBookPeerController) HandleAbPeerAdd() mvc.Result {
	abGuid := c.Ctx.Params().Get("guid")

	var form api.AbPeer
	err := c.Ctx.ReadJSON(&form)
	if err != nil {
		return mvc.Response{
			Object: iris.Map{
				"error": err.Error(),
			},
		}
	}

	ab, failure := c.book(abGuid, writeBook)
	if failure != nil {
		return failure
	}
	if form.Id == "" {
		return mvc.Response{Code: iris.StatusBadRequest, Object: iris.Map{"error": "missing peer id"}}
	}

	if form.Tags == nil {
		form.Tags = []string{}
	}
	peerTags, err := json.Marshal(form.Tags)
	if err != nil {
		return mvc.Response{Object: iris.Map{"error": err.Error()}}
	}
	peer := model.Peer{
		UserId:           ab.UserId,
		AbId:             ab.Id,
		RustdeskId:       form.Id,
		Username:         form.Username,
		Hostname:         form.Hostname,
		Platform:         form.Platform,
		Alias:            form.Alias,
		Note:             form.Note,
		Hash:             form.Hash,
		Password:         form.Password,
		Tags:             string(peerTags),
		ForceAlwaysRelay: form.ForceAlwaysRelay == "true",
		RdpPort:          form.RdpPort,
		RdpUsername:      form.RdpUsername,
		LoginName:        form.LoginName,
		SameServer:       bool(form.SameServer),
	}
	err = c.writeForOwner(ab.UserId, func(session *xorm.Session) error {
		exists, err := session.Where("user_id=? AND ab_id=? AND rustdesk_id=?", ab.UserId, ab.Id, peer.RustdeskId).Exist(&model.Peer{})
		if err != nil || exists {
			return err
		}
		room, err := accountHasRoom(session, ab.UserId, false, 1)
		if err != nil {
			return err
		}
		if !room {
			return errors.New("exceed_max_devices")
		}
		if ab.MaxPeer > 0 {
			total, err := session.Where("user_id=? AND ab_id=?", ab.UserId, ab.Id).Count(&model.Peer{})
			if err != nil {
				return err
			}
			if total >= int64(ab.MaxPeer) {
				return errors.New("exceed_max_devices")
			}
		}
		_, err = session.Insert(&peer)
		return err
	})
	if err != nil {
		return mvc.Response{
			Object: iris.Map{
				"error": err.Error(),
			},
		}
	}
	return mvc.Response{
		Text: "",
	}
}

func (c *AddressBookPeerController) HandleAbPeerUpdate() mvc.Result {
	abGuid := c.Ctx.Params().Get("guid")

	var fields map[string]json.RawMessage
	if err := c.Ctx.ReadJSON(&fields); err != nil {
		return mvc.Response{Code: iris.StatusBadRequest, Object: iris.Map{"error": "invalid peer update"}}
	}
	var rustdeskId string
	if err := json.Unmarshal(fields["id"], &rustdeskId); err != nil || rustdeskId == "" {
		return mvc.Response{Code: iris.StatusBadRequest, Object: iris.Map{"error": "missing peer id"}}
	}

	updates := make(map[string]any)
	for _, field := range []string{"alias", "note", "hash", "password", "username", "hostname", "platform", "rdpPort", "rdpUsername", "loginName"} {
		if raw, ok := fields[field]; ok {
			var value string
			if err := json.Unmarshal(raw, &value); err != nil {
				return mvc.Response{Code: iris.StatusBadRequest, Object: iris.Map{"error": "invalid " + field}}
			}
			updates[field] = value
		}
	}
	for field, column := range map[string]string{"forceAlwaysRelay": "forceAlwaysRelay", "same_server": "sameServer"} {
		if raw, ok := fields[field]; ok {
			var value api.PeerServerFlag
			if err := json.Unmarshal(raw, &value); err != nil {
				return mvc.Response{Code: iris.StatusBadRequest, Object: iris.Map{"error": "invalid " + field}}
			}
			updates[column] = bool(value)
		}
	}
	if raw, ok := fields["tags"]; ok {
		var tags []string
		if err := json.Unmarshal(raw, &tags); err != nil {
			return mvc.Response{Code: iris.StatusBadRequest, Object: iris.Map{"error": "invalid tags"}}
		}
		if tags == nil {
			tags = []string{}
		}
		encodedTags, err := json.Marshal(tags)
		if err != nil {
			return mvc.Response{Object: iris.Map{"error": err.Error()}}
		}
		updates["tags"] = string(encodedTags)
	}

	ab, failure := c.book(abGuid, writeBook)
	if failure != nil {
		return failure
	}
	err := c.writeForOwner(ab.UserId, func(s *xorm.Session) error {
		var peer model.Peer
		found, err := s.Where("user_id=? AND ab_id=? AND rustdesk_id=?", ab.UserId, ab.Id, rustdeskId).Get(&peer)
		if err != nil {
			return err
		}
		if !found {
			return errors.New("peer not found")
		}
		if len(updates) == 0 {
			return nil
		}
		updates["updated_at"] = time.Now()
		_, err = s.Table(&model.Peer{}).ID(peer.Id).Update(updates)
		return err
	})
	if err != nil {
		return mvc.Response{Object: iris.Map{"error": err.Error()}}
	}

	return mvc.Response{
		Text: "",
	}
}

func (c *AddressBookPeerController) HandleAbPeerDelete() mvc.Result {
	abGuid := c.Ctx.Params().Get("guid")

	var ids []string
	err := c.Ctx.ReadBody(&ids)
	if err != nil {
		return mvc.Response{
			Object: iris.Map{
				"error": err.Error(),
			},
		}
	}

	ab, failure := c.book(abGuid, writeBook)
	if failure != nil {
		return failure
	}
	if len(ids) > 0 {
		if _, err := c.Db.Where("user_id = ? and ab_id = ?", ab.UserId, ab.Id).In("rustdesk_id", ids).Delete(&model.Peer{}); err != nil {
			return mvc.Response{Object: iris.Map{"error": err.Error()}}
		}
	}
	return mvc.Response{}
}
