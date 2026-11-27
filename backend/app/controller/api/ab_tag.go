package api

import (
	"rustdesk-api-server-pro/app/form/api"
	"rustdesk-api-server-pro/app/model"

	"github.com/kataras/iris/v12"
	"github.com/kataras/iris/v12/mvc"
)

type AddressBookTagController struct {
	basicController
}

func (c *AddressBookTagController) BeforeActivation(b mvc.BeforeActivation) {
	b.Handle("POST", "ab/tags/{guid:string}", "HandleAbTags")
	b.Handle("POST", "ab/tag/add/{guid:string}", "HandleAbTagAdd")
	b.Handle("PUT", "ab/tag/update/{guid:string}", "HandleAbTagUpdate")
	b.Handle("PUT", "ab/tag/rename/{guid:string}", "HandleAbTagRename")
	b.Handle("DELETE", "ab/tag/{guid:string}", "HandleAbTagDelete")
}

func (c *AddressBookTagController) HandleAbTags() mvc.Result {
	abGuid := c.Ctx.Params().Get("guid")

	ab, failure := c.book(abGuid, readBook)
	if failure != nil {
		return failure
	}

	tags := make([]model.AddressBookTag, 0)
	err := c.Db.Where("user_id = ? and ab_id = ?", ab.UserId, ab.Id).Find(&tags)
	if err != nil {
		return mvc.Response{
			Object: iris.Map{
				"error": err.Error(),
			},
		}
	}

	data := make([]iris.Map, 0)
	for _, tag := range tags {
		data = append(data, iris.Map{
			"name":  tag.Name,
			"color": tag.Color,
		})
	}

	return mvc.Response{
		Object: data,
	}
}

func (c *AddressBookTagController) HandleAbTagAdd() mvc.Result {
	abGuid := c.Ctx.Params().Get("guid")

	var form api.AbTagForm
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

	abTag := model.AddressBookTag{
		UserId: ab.UserId,
		AbId:   ab.Id,
		Name:   form.Name,
		Color:  form.Color,
	}
	_, err = c.Db.Insert(&abTag)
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

func (c *AddressBookTagController) HandleAbTagUpdate() mvc.Result {
	abGuid := c.Ctx.Params().Get("guid")

	var form api.AbTagForm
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

	_, err = c.Db.Where("user_id = ? and ab_id = ? and name = ?", ab.UserId, ab.Id, form.Name).Update(&model.AddressBookTag{
		Color: form.Color,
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

func (c *AddressBookTagController) HandleAbTagRename() mvc.Result {
	abGuid := c.Ctx.Params().Get("guid")

	var form api.AbTagRenameForm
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

	_, err = c.Db.Where("user_id = ? and ab_id = ? and name = ?", ab.UserId, ab.Id, form.Old).Update(&model.AddressBookTag{
		Name: form.New,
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

func (c *AddressBookTagController) HandleAbTagDelete() mvc.Result {
	abGuid := c.Ctx.Params().Get("guid")

	var names []string
	err := c.Ctx.ReadBody(&names)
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

	if len(names) > 0 {
		if _, err := c.Db.Where("user_id = ? and ab_id = ?", ab.UserId, ab.Id).In("name", names).Delete(&model.AddressBookTag{}); err != nil {
			return mvc.Response{Code: iris.StatusInternalServerError, Object: iris.Map{"error": "could not delete tags"}}
		}
	}

	return mvc.Response{}
}
