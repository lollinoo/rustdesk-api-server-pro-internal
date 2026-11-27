package api

import (
	"rustdesk-api-server-pro/app/model"
	"rustdesk-api-server-pro/db"

	"github.com/kataras/iris/v12"
	"github.com/kataras/iris/v12/mvc"
	"xorm.io/xorm"
)

type PeerController struct {
	basicController
}

func (c *PeerController) GetPeers() mvc.Result {
	current := c.Ctx.URLParamIntDefault("current", 1)
	pageSize := c.Ctx.URLParamIntDefault("pageSize", 10)
	status := c.Ctx.URLParam("status")
	if status != "" && status != "0" && status != "1" {
		return mvc.Response{Code: iris.StatusBadRequest, Object: iris.Map{"error": "invalid peer status"}}
	}

	user := c.currentUser()

	// A peer is online when an associated device currently reports online.
	const online = "EXISTS (SELECT 1 FROM device WHERE device.rustdesk_id = peer.rustdesk_id AND device.is_online = 1)"
	query := func() *xorm.Session {
		q := c.Db.Table(&model.Peer{}).Where("user_id = ?", user.Id)
		switch status {
		case "1":
			q.And(online)
		case "0":
			q.And("NOT " + online)
		}
		return q
	}

	pagination := db.NewPagination(current, pageSize)
	var peerList []struct {
		model.Peer `xorm:"extends"`
		Status     int
	}
	total, err := query().Count(&model.Peer{})
	if err == nil {
		err = query().Select("peer.*, "+online+" AS status").Desc("id").Limit(pagination.PageSize, (pagination.PageNo-1)*pagination.PageSize).Find(&peerList)
	}
	if err != nil {
		return mvc.Response{
			Object: iris.Map{
				"error": err.Error(),
			},
		}
	}
	data := make([]iris.Map, 0)
	for _, p := range peerList {
		data = append(data, iris.Map{
			"id": p.RustdeskId,
			"info": iris.Map{
				"username":    p.Username,
				"os":          p.Platform,
				"device_name": p.Hostname,
			},
			"status":    p.Status,
			"user":      user.Username,
			"user_name": p.LoginName,
		})
	}
	return mvc.Response{
		Object: iris.Map{
			"total": total,
			"data":  data,
		},
	}
}
