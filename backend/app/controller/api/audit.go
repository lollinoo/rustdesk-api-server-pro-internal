package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"rustdesk-api-server-pro/app/form/api"
	"rustdesk-api-server-pro/app/model"

	"github.com/google/uuid"
	"github.com/kataras/iris/v12"
	"github.com/kataras/iris/v12/mvc"
	"xorm.io/xorm"
)

type AuditController struct {
	basicController
}

func (c *AuditController) PostAuditConn() mvc.Result {
	var form api.AuditForm
	if err := c.Ctx.ReadJSON(&form); err != nil || form.Id == "" {
		return invalidAudit()
	}
	sessionID := form.SessionId.String()
	if sessionID == "" {
		sessionID = "0"
	}
	if _, err := strconv.ParseUint(sessionID, 10, 64); err != nil {
		return invalidAudit()
	}

	if form.Note != nil {
		// Notes belong to the authenticated session that claimed the audit GUID.
		return mvc.Response{Code: iris.StatusGone, Object: iris.Map{"error": "use the token-bound audit note endpoint"}}
	}

	if form.Action != "new" && form.Action != "close" && (form.Action != "" || len(form.Peer) == 0) {
		return invalidAudit()
	}

	return c.writeAudit("conn", form.AuditEvent, func(db *xorm.Session) error {
		if form.Action == "new" {
			_, err := db.Insert(&model.Audit{
				ReportVerified: true,
				ConnId:         form.ConnId,
				RustdeskId:     form.Id,
				IP:             form.IP,
				SessionId:      sessionID,
				Uuid:           form.Uuid,
				Guid:           uuid.NewString(),
				ConnAuditRef:   form.ConnAuditRef,
			})
			return err
		}

		var audit model.Audit
		query := db.Where("rustdesk_id = ? AND uuid = ? AND conn_id = ? AND report_verified = 1", form.Id, form.Uuid, form.ConnId)
		if form.Action == "close" && sessionID != "0" {
			query.And("(session_id = ? OR session_id = '0' OR session_id = '')", sessionID)
		}
		found, err := query.Desc("id").Get(&audit)
		if err != nil {
			return err
		}
		if !found {
			if form.Nonce != "" {
				return errors.New("opening connection audit is unavailable")
			}
			return nil
		}

		if form.Action == "close" {
			if !audit.ClosedAt.IsZero() {
				return nil
			}
			_, err = db.ID(audit.Id).Cols("closed_at").Update(&model.Audit{ClosedAt: time.Now()})
			return err
		}

		peer, err := json.Marshal(form.Peer)
		if err != nil {
			return err
		}
		_, err = db.ID(audit.Id).Cols("session_id", "type", "peer", "primary_auth", "two_factor").
			Update(&model.Audit{
				SessionId:   sessionID,
				Type:        form.Type,
				Peer:        string(peer),
				PrimaryAuth: form.PrimaryAuth,
				TwoFactor:   form.TwoFactor,
			})
		return err
	})
}

func (c *AuditController) PostAuditFile() mvc.Result {
	var form api.FileAuditForm
	if err := c.Ctx.ReadJSON(&form); err != nil || form.Id == "" {
		return invalidAudit()
	}
	return c.writeAudit("file", form.AuditEvent, func(db *xorm.Session) error {
		_, err := db.Insert(&model.FileTransfer{
			ReportVerified: true,
			RustdeskId:     form.Id,
			ConnId:         form.ConnId,
			Info:           form.Info,
			IsFile:         form.IsFile,
			Path:           form.Path,
			PeerId:         form.PeerId,
			Type:           form.Type,
			Uuid:           form.Uuid,
		})
		return err
	})
}

func (c *AuditController) PostAuditAlarm() mvc.Result {
	var form api.AlarmAuditForm
	if err := c.Ctx.ReadJSON(&form); err != nil || form.Id == "" {
		return invalidAudit()
	}
	return c.writeAudit("alarm", form.AuditEvent, func(db *xorm.Session) error {
		_, err := db.Insert(&model.AuditAlarm{
			ReportVerified: true,
			RustdeskId:     form.Id,
			Uuid:           form.Uuid,
			ConnId:         form.ConnId,
			Type:           form.Type,
			Info:           form.Info,
			ConnAuditRef:   form.ConnAuditRef,
		})
		return err
	})
}

func invalidAudit() mvc.Result {
	return mvc.Response{Code: iris.StatusBadRequest, Object: iris.Map{"error": "invalid audit event"}}
}

func (c *AuditController) auditResult(err error) mvc.Result {
	if err != nil {
		c.Ctx.Application().Logger().Errorf("Could not store RustDesk audit event: %v", err)
		return mvc.Response{Code: iris.StatusInternalServerError, Object: iris.Map{"error": "Could not store audit event"}}
	}
	// The client uses an empty response to acknowledge successful ingestion.
	return mvc.Response{}
}

func (c *AuditController) writeAudit(kind string, event api.AuditEvent, write func(*xorm.Session) error) mvc.Result {
	session := c.Db.NewSession()
	defer session.Close()

	nonce, err := uuid.Parse(event.Nonce)
	if err != nil {
		return invalidAudit()
	}
	scope, err := json.Marshal([]string{kind, event.Id, event.Uuid, nonce.String()})
	if err != nil {
		return c.auditResult(err)
	}
	hash := sha256.Sum256(scope)
	marker := model.AuditNonce{
		Key:       hex.EncodeToString(hash[:]),
		ExpiresAt: time.Now().Add(5 * time.Minute).Unix(),
	}

	if err := session.Begin(); err != nil {
		return c.auditResult(err)
	}
	// A committed nonce acknowledges a previous write. Reserve it in the same
	// transaction so failed writes remain eligible for a client retry.
	if _, err := session.Insert(&marker); err != nil {
		_ = session.Rollback()
		var existing model.AuditNonce
		found, lookupErr := c.Db.ID(marker.Key).Get(&existing)
		if found && lookupErr == nil {
			return c.auditResult(nil)
		}
		return c.auditResult(errors.Join(err, lookupErr))
	}
	if err := write(session); err != nil {
		_ = session.Rollback()
		return c.auditResult(err)
	}
	return c.auditResult(session.Commit())
}
