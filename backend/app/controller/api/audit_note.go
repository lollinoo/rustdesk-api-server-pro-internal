package api

import (
	"encoding/json"
	"strconv"

	"rustdesk-api-server-pro/app/model"

	"github.com/google/uuid"
	"github.com/kataras/iris/v12"
	"github.com/kataras/iris/v12/mvc"
)

type AuditNoteController struct {
	basicController
}

func (c *AuditNoteController) GetAuditConnActive() mvc.Result {
	id := c.Ctx.URLParam("id")
	sessionID := c.Ctx.URLParam("session_id")
	connType, err := c.Ctx.URLParamInt("conn_type")
	number, sessionErr := strconv.ParseUint(sessionID, 10, 64)
	if id == "" || err != nil || sessionErr != nil || number == 0 {
		return invalidAudit()
	}

	var audit model.Audit
	found, err := c.Db.Where("rustdesk_id = ? AND session_id = ? AND type = ?", id, sessionID, connType).
		Desc("id").Get(&audit)
	if err != nil {
		return mvc.Response{Code: iris.StatusInternalServerError}
	}
	if !found || !audit.ClosedAt.IsZero() || audit.Guid == "" || !c.isAuditPeer(audit) {
		return emptyAuditGuid()
	}

	tokenID := c.currentAuthToken().Id
	if audit.NoteTokenId == 0 {
		// The requesting client proves knowledge of the session ID. Bind the
		// note to this token so another login using the same device ID cannot edit it.
		n, err := c.Db.ID(audit.Id).And("(note_token_id IS NULL OR note_token_id = 0)").
			Cols("note_token_id").Update(&model.Audit{NoteTokenId: tokenID})
		if err != nil {
			return mvc.Response{Code: iris.StatusInternalServerError}
		}
		if n == 0 {
			return emptyAuditGuid()
		}
	} else if audit.NoteTokenId != tokenID {
		return emptyAuditGuid()
	}
	return mvc.Response{Object: audit.Guid}
}

func (c *AuditNoteController) PutAudit() mvc.Result {
	var form struct {
		Guid string  `json:"guid"`
		Note *string `json:"note"`
	}
	if err := c.Ctx.ReadJSON(&form); err != nil || form.Note == nil {
		return invalidAudit()
	}
	guid, err := uuid.Parse(form.Guid)
	if err != nil {
		return invalidAudit()
	}

	var audit model.Audit
	found, err := c.Db.Where("guid = ?", guid.String()).Get(&audit)
	if err != nil {
		return mvc.Response{Code: iris.StatusInternalServerError}
	}
	if !found || audit.NoteTokenId != c.currentAuthToken().Id {
		return mvc.Response{Code: iris.StatusNotFound}
	}
	if _, err := c.Db.ID(audit.Id).Cols("note").Update(&model.Audit{Note: *form.Note}); err != nil {
		return mvc.Response{Code: iris.StatusInternalServerError}
	}
	return mvc.Response{}
}

func (c *AuditNoteController) isAuditPeer(audit model.Audit) bool {
	var peer []string
	auth := c.currentAuthToken()
	return json.Unmarshal([]byte(audit.Peer), &peer) == nil && len(peer) > 0 &&
		auth.RustdeskId != "" && peer[0] == auth.RustdeskId
}

func emptyAuditGuid() mvc.Result {
	// The client retries with a bounded delay while the session is being logged.
	return mvc.Response{ContentType: "application/json", Text: `""`}
}
