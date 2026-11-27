package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"rustdesk-api-server-pro/app/model"
	"rustdesk-api-server-pro/config"

	mail "github.com/wneessen/go-mail"
	"xorm.io/xorm"
)

type MailService struct {
	mailer *mail.Client
	from   string
	db     *xorm.Engine
}

func NewMailService(cfg *config.SmtpConfig, db *xorm.Engine) (*MailService, error) {
	if cfg == nil || cfg.Host == "" || cfg.Port <= 0 || cfg.From == "" {
		return nil, errors.New("email verification requires an SMTP host, port and sender")
	}
	options := []mail.Option{mail.WithPort(cfg.Port), mail.WithTimeout(10 * time.Second)}
	switch strings.ToLower(cfg.Encryption) {
	case "starttls":
		options = append(options, mail.WithTLSPolicy(mail.TLSMandatory))
	case "ssl/tls":
		options = append(options, mail.WithSSL())
	case "none":
		options = append(options, mail.WithTLSPolicy(mail.NoTLS))
	default:
		return nil, errors.New("SMTP encryption must be none, starttls or ssl/tls")
	}
	if cfg.Username != "" || cfg.Password != "" {
		options = append(options, mail.WithSMTPAuth(mail.SMTPAuthAutoDiscover), mail.WithUsername(cfg.Username), mail.WithPassword(cfg.Password))
	}
	client, err := mail.NewClient(cfg.Host, options...)
	if err != nil {
		return nil, err
	}
	return &MailService{mailer: client, from: cfg.From, db: db}, nil
}

func (service *MailService) GetMailTemplateByType(t int) (*model.MailTemplate, error) {
	var tpl model.MailTemplate
	found, err := service.db.Where("type = ?", t).Desc("id").Get(&tpl)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errors.New("mail template is missing")
	}
	return &tpl, nil
}

func (service *MailService) Send(userId, tplId int, to, uuid string, vars map[string]string) error {
	var template model.MailTemplate
	found, err := service.db.ID(tplId).Get(&template)
	if err != nil {
		return err
	}
	if !found {
		return errors.New("mail template is missing")
	}
	body := template.Contents
	for k, v := range vars {
		body = strings.ReplaceAll(body, k, v)
	}
	msg := mail.NewMsg()
	if err = msg.From(service.from); err != nil {
		return err
	}
	if err = msg.To(to); err != nil {
		return err
	}
	msg.Subject(template.Subject)
	msg.SetBodyString(mail.TypeTextHTML, body)
	log := model.MailLogs{UserId: userId, TplId: tplId, From: service.from, To: to, Uuid: uuid, Subject: template.Subject, Status: model.MAIL_SEND_OK}
	// Preserve delivery metadata for challenges. The rendered code belongs only in the message.
	_, includesCode := vars["{$code}"]
	if template.Type == model.MAIL_TPL_TYPE_OTHER && !includesCode {
		log.RetainBody = true
		log.Contents = body
	}
	if err = service.mailer.DialAndSend(msg); err != nil {
		log.Status = model.MAIL_SEND_ERR
		log.Logs = "SMTP delivery failed"
	}
	_, logErr := service.db.Insert(&log)
	if logErr != nil {
		return errors.Join(err, fmt.Errorf("record mail delivery: %w", logErr))
	}
	return err
}
