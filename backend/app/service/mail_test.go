package service

import (
	"bufio"
	"fmt"
	"net"
	"net/textproto"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
	"rustdesk-api-server-pro/app/model"
	"rustdesk-api-server-pro/config"
	"xorm.io/xorm"
)

func TestVerificationMailTransportAndHistory(t *testing.T) {
	db, err := xorm.NewEngine("sqlite", filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Sync(new(model.MailTemplate), new(model.MailLogs)); err != nil {
		t.Fatal(err)
	}
	if _, err := NewMailService(nil, db); err == nil {
		t.Fatal("accepted missing SMTP")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	cfg := config.SmtpConfig{Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port, From: "from@example.test", Encryption: "invalid"}
	if _, err := NewMailService(&cfg, db); err == nil {
		t.Fatal("accepted invalid encryption setting")
	}
	cfg.Encryption = "none"
	service, err := NewMailService(&cfg, db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.GetMailTemplateByType(model.MAIL_TPL_TYPE_LOGIN_VERIFY); err == nil {
		t.Fatal("missing template accepted")
	}
	if err := service.Send(1, 100, "to@example.test", "absent", nil); err == nil {
		t.Fatal("deleted template accepted")
	}
	tpl := model.MailTemplate{Type: model.MAIL_TPL_TYPE_LOGIN_VERIFY, Subject: "Login", Contents: "Your code is {$code}"}
	if _, err := db.Insert(&tpl); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"starttls", "none"} {
		t.Run(mode, func(t *testing.T) {
			cfg.Encryption = mode
			service, err := NewMailService(&cfg, db)
			if err != nil {
				t.Fatal(err)
			}
			delivered := make(chan string, 1)
			go func() {
				body := ""
				defer func() { delivered <- body }()
				conn, err := listener.Accept()
				if err != nil {
					return
				}
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
				reader := textproto.NewReader(bufio.NewReader(conn))
				fmt.Fprint(conn, "220 localhost ready\r\n")
				for {
					line, err := reader.ReadLine()
					if err != nil {
						return
					}
					switch {
					case strings.HasPrefix(line, "EHLO"):
						fmt.Fprint(conn, "250-localhost\r\n250 8BITMIME\r\n")
					case line == "DATA":
						fmt.Fprint(conn, "354 continue\r\n")
						msg, err := reader.ReadDotBytes()
						if err != nil {
							return
						}
						body = string(msg)
						fmt.Fprint(conn, "250 accepted\r\n")
					case line == "QUIT":
						fmt.Fprint(conn, "221 bye\r\n")
						return
					case line == "STARTTLS":
						fmt.Fprint(conn, "502 unsupported\r\n")
					default:
						fmt.Fprint(conn, "250 OK\r\n")
					}
				}
			}()
			const code = "CODEFIXTURE"
			err = service.Send(1, tpl.Id, "to@example.test", mode, map[string]string{"{$code}": code})
			msg := <-delivered
			if mode == "none" && (err != nil || !strings.Contains(msg, code)) {
				t.Fatalf("delivery: %v, %q", err, msg)
			}
			if mode == "starttls" && (err == nil || msg != "") {
				t.Fatal("delivered without mandatory STARTTLS")
			}
			var row model.MailLogs
			found, err := db.Where("uuid = ?", mode).Get(&row)
			if err != nil || !found || strings.Contains(row.Contents+row.Logs, code) {
				t.Fatalf("bad history: %+v (%v)", row, err)
			}
		})
	}
}
