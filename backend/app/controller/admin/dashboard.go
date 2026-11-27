package admin

import (
	"rustdesk-api-server-pro/app/model"
	"time"

	"github.com/kataras/iris/v12"
	"github.com/kataras/iris/v12/mvc"
	"rustdesk-api-server-pro/config"
)

type DashboardController struct {
	basicController
}

func (c *DashboardController) GetDashboardStat() mvc.Result {

	userCount, err := c.Db.Count(&model.User{})
	if err != nil {
		return c.Error(nil, err.Error())
	}

	deviceCount, err := c.Db.Count(&model.Device{})
	if err != nil {
		return c.Error(nil, err.Error())
	}

	onlineCount, err := c.Db.Where("is_online = 1").Count(&model.Device{})
	if err != nil {
		return c.Error(nil, err.Error())
	}

	visitsCount, err := c.Db.Count(&model.Audit{})
	if err != nil {
		return c.Error(nil, err.Error())
	}

	return c.Success(iris.Map{
		"userCount":   userCount,
		"deviceCount": deviceCount,
		"onlineCount": onlineCount,
		"visitsCount": visitsCount,
	}, "ok")
}

func (c *DashboardController) GetDashboardLineCharts() mvc.Result {
	return c.dashboardLineCharts(time.Now().In(c.Db.DatabaseTZ))
}

func (c *DashboardController) dashboardLineCharts(now time.Time) mvc.Result {
	year, month, day := now.Date()
	today := time.Date(year, month, day, 0, 0, 0, 0, now.Location())
	monday := today.AddDate(0, 0, -(int(today.Weekday())+6)%7)
	start := monday.Format(config.TimeFormat)
	end := monday.AddDate(0, 0, 7).Format(config.TimeFormat)

	type lineChartsData struct {
		Value int    `json:"value"`
		Date  string `json:"date"`
	}

	var userList = make([]lineChartsData, 0)
	err := c.Db.Table(&model.User{}).Select("count(*) as `value`, date(created_at) as `date`").Where("created_at >= ? and created_at < ?", start, end).GroupBy("`date`").Find(&userList)
	if err != nil {
		return c.Error(nil, err.Error())
	}

	var userData = make(map[string]int)
	for _, r := range userList {
		userData[r.Date] = r.Value
	}

	var deviceList = make([]lineChartsData, 0)
	err = c.Db.Table(&model.Device{}).Select("count(*) as `value`, date(created_at) as `date`").Where("created_at >= ? and created_at < ?", start, end).GroupBy("`date`").Find(&deviceList)
	if err != nil {
		return c.Error(nil, err.Error())
	}

	var deviceData = make(map[string]int)
	for _, r := range deviceList {
		deviceData[r.Date] = r.Value
	}

	var xDateLine []string
	var seriesUser []int
	var seriesDevice []int
	for i := 0; i < 7; i++ {
		s := monday.AddDate(0, 0, i).Format(time.DateOnly)
		xDateLine = append(xDateLine, s)
		seriesUser = append(seriesUser, userData[s])
		seriesDevice = append(seriesDevice, deviceData[s])
	}

	return c.Success(iris.Map{
		"xAxis": xDateLine,
		"users": seriesUser,
		"peer":  seriesDevice,
	}, "ok")
}

type pieChartsData struct {
	Value int    `json:"value"`
	Name  string `json:"name"`
}

func (c *DashboardController) GetDashboardPieCharts() mvc.Result {
	pieMap := make([]pieChartsData, 0)
	err := c.Db.Table(&model.Device{}).GroupBy("`name`").Select("coalesce(nullif(os, ''), 'unknown') as `name`, count(*) as `value`").Find(&pieMap)
	if err != nil {
		return c.Error(nil, err.Error())
	}
	return c.Success(pieMap, "ok")
}
