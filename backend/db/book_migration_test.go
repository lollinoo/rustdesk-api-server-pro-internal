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

func TestMergePersonalBooks(t *testing.T) {
	e, err := xorm.NewEngine("sqlite", filepath.Join(t.TempDir(), "books.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if err := e.Sync(&model.AddressBook{}, &model.Peer{}, &model.AddressBookTag{}, &model.AddressBookGrant{}); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		ab := model.AddressBook{Id: i, Name: model.PersonalAddressBookName, UserId: 9, Shared: i == 2}
		if _, err := e.Insert(&ab); err != nil {
			t.Fatal(err)
		}
		if _, err := e.Insert(&model.Peer{UserId: 9, AbId: i, RustdeskId: "same"}, &model.AddressBookTag{UserId: 9, AbId: i, Name: "same"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.Insert(&model.Peer{UserId: 9, AbId: 3, RustdeskId: "another"}, &model.AddressBookTag{UserId: 9, AbId: 3, Name: "another"}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := MigratePersonalBooks(e); err != nil {
			t.Fatal(err)
		}
	}
	for _, m := range []any{&model.AddressBookTag{}, &model.Peer{}} {
		total, err := e.Where("ab_id=1").Count(m)
		if err != nil || total != 2 {
			t.Fatalf("personal entries %d: %v", total, err)
		}
		total, err = e.Where("ab_id=2").Count(m)
		if err != nil || total != 1 {
			t.Fatalf("shared entries %d: %v", total, err)
		}
	}
	var ab model.AddressBook
	found, err := e.Where("personal_owner=9").Get(&ab)
	if !found || err != nil || ab.Id != 1 {
		t.Fatal(ab, err)
	}
}
