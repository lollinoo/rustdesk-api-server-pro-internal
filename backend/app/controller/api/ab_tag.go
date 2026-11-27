package api

import (
	"encoding/json"
	"errors"
	"rustdesk-api-server-pro/app/form/api"
	"rustdesk-api-server-pro/app/model"
	"xorm.io/xorm"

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

	if form.Old == "" || form.New == "" {
		return mvc.Response{Code: iris.StatusBadRequest, Object: iris.Map{"error": "missing tag name"}}
	}
	if form.Old == form.New {
		return mvc.Response{}
	}
	return c.changeTagNames(ab, []string{form.Old}, form.New)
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

	if len(names) == 0 {
		return mvc.Response{}
	}
	return c.changeTagNames(ab, names, "")
}

// An empty replacement removes each named tag. Save the definitions and all
// peer assignments together so readers never observe a partially applied edit.
func (c *AddressBookTagController) changeTagNames(ab model.AddressBook, names []string, replacement string) mvc.Result {
	err := c.writeForOwner(ab.UserId, func(s *xorm.Session) error {
		query := func() *xorm.Session { return s.Where("user_id=? AND ab_id=?", ab.UserId, ab.Id) }
		var defs []model.AddressBookTag
		if err := query().In("name", names).Find(&defs); err != nil {
			return err
		}
		if len(defs) == 0 {
			return nil
		}
		old := map[string]bool{}
		for _, def := range defs {
			old[def.Name] = true
		}
		if replacement == "" {
			if _, err := query().In("name", names).Delete(&model.AddressBookTag{}); err != nil {
				return err
			}
		} else {
			exists, err := query().And("name=? AND id<>?", replacement, defs[0].Id).Exist(&model.AddressBookTag{})
			if err != nil {
				return err
			}
			if exists {
				return errors.New("tag name already exists")
			}
			if _, err := query().In("name", names).Cols("name").Update(&model.AddressBookTag{Name: replacement}); err != nil {
				return err
			}
		}
		var peers []model.Peer
		if err := query().Cols("id", "tags").Find(&peers); err != nil {
			return err
		}
		for _, peer := range peers {
			if peer.Tags == "" {
				continue
			}
			var tags []string
			if err := json.Unmarshal([]byte(peer.Tags), &tags); err != nil {
				return err
			}
			result := make([]string, 0, len(tags))
			changed, hasReplacement := false, false
			for _, tag := range tags {
				if old[tag] {
					changed = true
					tag = replacement
					if tag == "" {
						continue
					}
				}
				if tag == replacement && replacement != "" {
					if hasReplacement {
						continue
					}
					hasReplacement = true
				}
				result = append(result, tag)
			}
			if changed {
				raw, err := json.Marshal(result)
				if err != nil {
					return err
				}
				if _, err := s.ID(peer.Id).Cols("tags").Update(&model.Peer{Tags: string(raw)}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return mvc.Response{Object: iris.Map{"error": err.Error()}}
	}
	return mvc.Response{}
}
