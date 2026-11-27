package api

import (
	"encoding/json"
	"errors"
	"rustdesk-api-server-pro/app/form/api"
	"rustdesk-api-server-pro/app/model"
	"rustdesk-api-server-pro/db"
	"strconv"
	"strings"

	"github.com/beevik/guid"
	"github.com/kataras/iris/v12"
	"github.com/kataras/iris/v12/mvc"
	"xorm.io/xorm"
)

type AddressBookController struct {
	basicController
}

// PostAbGet is used by Sciter clients for the legacy address book.
func (c *AddressBookController) PostAbGet() mvc.Result {
	return c.GetAb()
}

func (c *AddressBookController) GetAb() mvc.Result {
	user := c.currentUser()
	tagList := make([]model.Tags, 0)
	err := c.Db.Where("user_id = ?", user.Id).Find(&tagList)
	if err != nil {
		return mvc.Response{
			Object: iris.Map{
				"error": err.Error(),
			},
		}
	}
	tags := make([]string, 0)
	tagColors := make(map[string]int64)
	for _, tag := range tagList {
		tags = append(tags, tag.Tag)
		colorCode, err := strconv.ParseInt(tag.Color, 10, 64)
		if err != nil {
			continue
		}
		tagColors[tag.Tag] = colorCode
	}

	peerList := make([]model.Peer, 0)
	err = c.Db.Where("user_id = ? AND (ab_id = 0 OR ab_id IS NULL)", user.Id).Find(&peerList)
	if err != nil {
		return mvc.Response{
			Object: iris.Map{
				"error": err.Error(),
			},
		}
	}
	peers := make([]iris.Map, 0)
	for _, peer := range peerList {
		var peerTags []string
		err := json.Unmarshal([]byte(peer.Tags), &peerTags)
		if err != nil {
			continue
		}
		peers = append(peers, iris.Map{
			"id":       peer.RustdeskId,
			"hash":     peer.Hash,
			"username": peer.Username,
			"hostname": peer.Hostname,
			"platform": peer.Platform,
			"alias":    peer.Alias,
			"tags":     peerTags,
		})
	}

	tagColorsJson, err := json.Marshal(tagColors)
	if err != nil {
		return mvc.Response{
			Object: iris.Map{
				"error": err.Error(),
			},
		}
	}

	dataJson, err := json.Marshal(iris.Map{
		"tags":       tags,
		"peers":      peers,
		"tag_colors": string(tagColorsJson),
	})
	if err != nil {
		return mvc.Response{
			Object: iris.Map{
				"error": err.Error(),
			},
		}
	}

	return mvc.Response{
		Object: iris.Map{
			"licensed_devices": user.LicensedDevices,
			"data":             string(dataJson),
		},
	}
}

func (c *AddressBookController) PostAb() mvc.Result {
	var abForm api.AbForm
	err := c.Ctx.ReadJSON(&abForm)
	if err != nil {
		return mvc.Response{
			Object: iris.Map{
				"error": err.Error(),
			},
		}
	}
	var abData api.AbData
	err = json.Unmarshal([]byte(abForm.Data), &abData)
	if err != nil {
		return mvc.Response{
			Object: iris.Map{
				"error": err.Error(),
			},
		}
	}
	if abData.Peers == nil || abData.Tags == nil {
		return mvc.Response{Code: iris.StatusBadRequest, Object: iris.Map{"error": "snapshot requires peers and tags arrays"}}
	}
	seen := make(map[string]bool, len(abData.Peers))
	for _, peer := range abData.Peers {
		if strings.TrimSpace(peer.Id) == "" || seen[peer.Id] {
			return mvc.Response{Code: iris.StatusBadRequest, Object: iris.Map{"error": "snapshot requires a distinct ID for each peer"}}
		}
		seen[peer.Id] = true
	}
	var tagColors map[string]int64
	if abData.TagColors != "" {
		if err := json.Unmarshal([]byte(abData.TagColors), &tagColors); err != nil {
			return mvc.Response{Object: iris.Map{"error": err.Error()}}
		}
	}

	user := c.currentUser()
	tags := make([]*model.Tags, 0)
	for _, tag := range abData.Tags {
		tags = append(tags, &model.Tags{
			UserId: user.Id,
			Tag:    tag,
			Color:  strconv.FormatInt(tagColors[tag], 10),
		})
	}
	peers := make([]*model.Peer, 0)
	for _, peer := range abData.Peers {
		peerTags := ""
		b, err := json.Marshal(peer.Tags)
		if err == nil {
			peerTags = string(b)
		}
		peers = append(peers, &model.Peer{
			UserId:     user.Id,
			RustdeskId: peer.Id,
			Hash:       peer.Hash,
			Username:   peer.Username,
			Hostname:   peer.Hostname,
			Platform:   peer.Platform,
			Alias:      peer.Alias,
			Tags:       peerTags,
		})
	}
	err = c.writeForOwner(user.Id, func(session *xorm.Session) error {
		room, err := accountHasRoom(session, user.Id, true, len(peers))
		if err != nil {
			return err
		}
		if !room {
			return errors.New("Number of equipment in excess of licenses")
		}
		if _, err := session.Where("user_id=?", user.Id).Delete(&model.Tags{}); err != nil {
			return err
		}
		if _, err := session.Where("user_id=? AND (ab_id=0 OR ab_id IS NULL)", user.Id).Delete(&model.Peer{}); err != nil {
			return err
		}
		if len(tags) > 0 {
			if _, err := session.Insert(tags); err != nil {
				return err
			}
		}
		if len(peers) > 0 {
			_, err = session.Omit("ab_id").Insert(peers)
		}
		return err
	})
	if err != nil {
		return mvc.Response{
			Object: iris.Map{
				"error": err.Error(),
			},
		}
	}

	return mvc.Response{}
}

func (c *AddressBookController) PostAbPersonal() mvc.Result {
	user := c.currentUser()
	var ab model.AddressBook
	err := c.writeForOwner(user.Id, func(s *xorm.Session) error {
		found, err := s.Where("personal_owner = ?", user.Id).Get(&ab)
		if err != nil || found {
			return err
		}
		ab = model.AddressBook{PersonalOwner: &user.Id, UserId: user.Id, Guid: guid.New().String(), Name: model.PersonalAddressBookName, Owner: user.Username, MaxPeer: model.MaxPeer, Note: "default address book", Rule: 3}
		_, err = s.Insert(&ab)
		return err
	})
	if err != nil {
		return mvc.Response{Code: iris.StatusInternalServerError, Object: iris.Map{"error": "could not load personal address book"}}
	}

	return mvc.Response{
		Object: iris.Map{
			"guid": ab.Guid,
		},
	}
}

func (c *AddressBookController) PostAbSettings() mvc.Result {
	user := c.currentUser()
	var ab model.AddressBook
	_, err := c.Db.Where("personal_owner = ?", user.Id).Get(&ab)
	if err != nil {
		return mvc.Response{Code: iris.StatusInternalServerError, Object: iris.Map{"error": "could not load address book settings"}}
	}
	return mvc.Response{
		Object: iris.Map{
			"max_peer_one_ab": ab.MaxPeer,
		},
	}
}

func (c *AddressBookController) PostAbSharedProfiles() mvc.Result {
	current := c.Ctx.URLParamIntDefault("current", 1)
	pageSize := c.Ctx.URLParamIntDefault("pageSize", 10)

	userID := c.currentUser().Id
	query := func() *xorm.Session {
		return accessibleBooks(c.Db.Context(c.Ctx.Request().Context()), userID, readBook).And("address_book.shared = 1")
	}
	pagination := db.NewPagination(current, pageSize)
	sharedAbList := make([]model.AddressBook, 0)
	total, err := query().Count(&model.AddressBook{})
	if err == nil {
		err = query().Select("address_book.guid, address_book.name, address_book.owner, address_book.note, CASE WHEN address_book_grant.id IS NULL THEN 3 WHEN address_book.rule < address_book_grant.rule THEN address_book.rule ELSE address_book_grant.rule END AS rule").
			Asc("address_book.id").Limit(pagination.PageSize, (pagination.PageNo-1)*pagination.PageSize).Find(&sharedAbList)
	}
	if err != nil {
		return mvc.Response{
			Object: iris.Map{
				"error": err.Error(),
			},
		}
	}
	data := make([]iris.Map, 0)
	for _, ab := range sharedAbList {
		data = append(data, iris.Map{
			"guid":  ab.Guid,
			"name":  ab.Name,
			"owner": ab.Owner,
			"note":  ab.Note,
			"rule":  ab.Rule,
		})
	}

	return mvc.Response{
		Object: iris.Map{
			"total": total,
			"data":  data,
		},
	}
}
