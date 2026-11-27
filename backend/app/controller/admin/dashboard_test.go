package admin

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/kataras/iris/v12"
	"github.com/kataras/iris/v12/mvc"
	"rustdesk-api-server-pro/app/model"
	_ "rustdesk-api-server-pro/db"
	"xorm.io/xorm"
)

func TestInventoryChartsAcrossCalendarBoundaries(t *testing.T) {
	for _, monday := range []string{"2026-11-02", "2026-11-30", "2026-12-28"} {
		t.Run(monday, func(t *testing.T) {
			engine, err := xorm.NewEngine("sqlite", filepath.Join(t.TempDir(), "charts.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer engine.Close()
			if err := engine.Sync(new(model.User), new(model.Device), new(model.Peer)); err != nil {
				t.Fatal(err)
			}
			start, _ := time.Parse(time.DateOnly, monday)
			sunday := start.AddDate(0, 0, 6)
			for _, stmt := range []struct {
				sql  string
				args []interface{}
			}{
				{"INSERT INTO user (created_at) VALUES (?)", []interface{}{start.Format(time.DateOnly) + " 10:00:00"}},
				{"INSERT INTO device (rustdesk_id, os, created_at) VALUES ('one','Linux',?),('two','Linux',?)", []interface{}{sunday.Format(time.DateOnly) + " 23:59:59", monday + " 00:00:00"}},
				{"INSERT INTO peer (rustdesk_id,platform,ab_id) VALUES ('one','Linux',1),('one','Linux',2),('one','Linux',3)", nil},
			} {
				if _, err := engine.Exec(append([]interface{}{stmt.sql}, stmt.args...)...); err != nil {
					t.Fatal(err)
				}
			}
			controller := DashboardController{basicController{Db: engine}}
			line := controller.dashboardLineCharts(start.AddDate(0, 0, 2)).(mvc.Response).Object.(iris.Map)["data"].(iris.Map)
			dates := line["xAxis"].([]string)
			if len(dates) != 7 {
				t.Fatalf("dates: %v", dates)
			}
			for i, date := range dates {
				if date != start.AddDate(0, 0, i).Format(time.DateOnly) {
					t.Errorf("date %d: %q", i, date)
				}
			}
			if !reflect.DeepEqual(line["peer"], []int{1, 0, 0, 0, 0, 0, 1}) || !reflect.DeepEqual(line["users"], []int{1, 0, 0, 0, 0, 0, 0}) {
				t.Fatal(line)
			}
			pie := controller.GetDashboardPieCharts().(mvc.Response).Object.(iris.Map)["data"].([]pieChartsData)
			if len(pie) != 1 || pie[0].Name != "Linux" || pie[0].Value != 2 {
				t.Fatal(pie)
			}
		})
	}
}
