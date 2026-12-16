package system

import (
	"arknights_bot/utils/httpx"
	"errors"
	"fmt"
	"github.com/PuerkitoBio/goquery"
	"github.com/spf13/viper"
	"github.com/tidwall/gjson"
	"html/template"
	"io"
	"regexp"
	"strings"
)

type CalendarInfo struct {
	Title string `json:"title"`
	Begin string `json:"begin"`
	Close string `json:"close"`
	End   string `json:"end"`
}

// loadCalendar 抓取活动日历
func loadCalendar() (map[string]template.HTML, error) {
	resp, err := httpx.Open(viper.GetString("api.calendar"))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return parseCalendar(resp.Body)
}

// parseCalendar 把日历页面整理成 日期 → 当天事项
func parseCalendar(page io.Reader) (map[string]template.HTML, error) {
	var calendarMap = make(map[string]template.HTML)
	doc, err := goquery.NewDocumentFromReader(page)
	if err != nil {
		return nil, err
	}
	text := doc.Text()
	begin := strings.Index(text, "{") + 1
	end := strings.Index(text, "}")
	if begin == 0 || end < begin {
		return nil, errors.New("活动日历响应格式错误")
	}
	reg := regexp.MustCompile("(\\[).*?(])")
	aaa := reg.FindAllStringSubmatch(text[begin:end], -1)
	var calendarInfo []CalendarInfo
	for _, a := range aaa {
		j := gjson.Parse(a[0])
		var c CalendarInfo
		c.Title = j.Get("0").String()
		c.Begin = fmt.Sprintf("%d-%02d-%02d", j.Get("1").Int(), j.Get("2").Int(), j.Get("3").Int())
		c.End = fmt.Sprintf("%d-%02d-%02d", j.Get("4").Int(), j.Get("5").Int(), j.Get("6").Int())
		if len(j.Array()) > 7 {
			c.Close = fmt.Sprintf("%d-%02d-%02d", j.Get("7").Int(), j.Get("8").Int(), j.Get("9").Int())
		}
		calendarInfo = append(calendarInfo, c)
	}

	for _, c := range calendarInfo {
		//beginTime, _ := time.ParseInLocation("2006-01-02", c.Begin, time.Local)
		//endTime, _ := time.ParseInLocation("2006-01-02", c.End, time.Local)
		//closeTime, _ := time.ParseInLocation("2006-01-02", c.Close, time.Local)
		title := c.Title
		if _, bHas := calendarMap[c.Begin]; bHas {
			calendarMap[c.Begin] = template.HTML(fmt.Sprintf("%s<li>开始 %s</li>", calendarMap[c.Begin], title))
		} else {
			calendarMap[c.Begin] = template.HTML("<li>开始 " + title + "</li>")
		}
		if _, eHas := calendarMap[c.End]; eHas {
			calendarMap[c.End] = template.HTML(fmt.Sprintf("%s<li>结束 %s</li>", calendarMap[c.End], title))
		} else {
			calendarMap[c.End] = template.HTML("<li>结束 " + c.Title + "</li>")
		}
		if c.Close != "" {
			if _, cHas := calendarMap[c.Close]; cHas {
				calendarMap[c.Close] = template.HTML(fmt.Sprintf("%s<li>关闭关卡 %s</li>", calendarMap[c.Close], title))
			} else {
				calendarMap[c.Close] = template.HTML("<li>关闭关卡" + c.Title + "</li>")
			}
		}
	}
	return calendarMap, nil
}
