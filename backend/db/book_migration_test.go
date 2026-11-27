package db

import (
	"path/filepath"
	"testing"

	"rustdesk-api-server-pro/app/model"
	"xorm.io/xorm"
)

func TestModernPeerMigration(t *testing.T) {
	engine, err := xorm.NewEngine("sqlite", filepath.Join(t.TempDir(), "books.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	for _, sql := range []string{
		"CREATE TABLE peer (id INTEGER PRIMARY KEY, user_id INTEGER, ab_id INTEGER, rustdesk_id VARCHAR(255), alias VARCHAR(255))",
		"INSERT INTO peer VALUES (1,1,0,'contact','legacy'),(2,1,0,'contact','legacy'),(3,1,2,'contact','edited'),(4,1,2,'contact','duplicate'),(5,1,3,'contact','other book')",
	} {
		if _, err := engine.Exec(sql); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ {
		if err := PreparePeerIdentity(engine); err != nil {
			t.Fatal(err)
		}
		if err := engine.Sync(&model.Peer{}); err != nil {
			t.Fatal(err)
		}
	}
	var peers []model.Peer
	if err := engine.Asc("id").Find(&peers); err != nil || len(peers) != 4 || peers[2].Alias != "edited" || peers[3].Alias != "other book" {
		t.Fatalf("migration returned %+v, %v", peers, err)
	}
	if _, err := engine.Insert(&model.Peer{UserId: 1, AbId: 2, RustdeskId: "contact"}); err == nil {
		t.Fatal("missing modern identity constraint")
	}
}
