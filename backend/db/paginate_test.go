package db

import (
	"math"
	"path/filepath"
	"testing"

	"rustdesk-api-server-pro/app/model"
	"xorm.io/xorm"
)

func TestPaginationBoundsAndTotals(t *testing.T) {
	engine, err := xorm.NewEngine("sqlite", filepath.Join(t.TempDir(), "pages.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	if err := engine.Sync(new(model.Device)); err != nil {
		t.Fatal(err)
	}
	query := func() *xorm.Session { return engine.Table(new(model.Device)) }
	empty := NewPagination(1, 10)
	var rows []model.Device
	if err := empty.Paginate(query, new(model.Device), &rows); err != nil {
		t.Fatal(err)
	}
	if empty.TotalPage != 0 || empty.PrevPage != 0 || empty.NextPage != 0 {
		t.Fatalf("empty result has navigation: %+v", empty)
	}
	for i := 0; i < 4; i++ {
		if _, err := engine.Insert(&model.Device{}); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ num, size, wantPages int }{{1, 2, 2}, {100, 2, 2}, {1, 3, 2}, {1, 10, 1}, {1, 0, -1}, {-1, 2, -1}, {0, 5, -1}, {1, -1, -1}, {1, 1001, -1}, {math.MaxInt, 2, -1}} {
		p := NewPagination(tc.num, tc.size)
		var rows []model.Device
		err := p.Paginate(query, new(model.Device), &rows)
		if tc.wantPages < 0 {
			if err == nil {
				t.Errorf("expected rejection for page %d size %d", tc.num, tc.size)
			}
			continue
		}
		if err != nil || p.TotalPage != tc.wantPages || p.LastPage() != tc.wantPages || p.PrevPage > tc.wantPages || p.NextPage > tc.wantPages {
			t.Errorf("page %d size %d: got %d, error %v", tc.num, tc.size, p.TotalPage, err)
		}
	}
}
