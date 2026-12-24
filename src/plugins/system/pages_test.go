package system

import (
	"arknights_bot/utils/model"
	"bytes"
	"html/template"
	"strings"
	"testing"
)

func renderPage(t *testing.T, name string, data any, want ...string) {
	t.Helper()
	tpl, err := template.ParseFiles("../../../template/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, data); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	for _, w := range want {
		if !strings.Contains(buf.String(), w) {
			t.Errorf("%s 缺少 %q", name, w)
		}
	}
}

func TestHelpAndHeadhuntPages(t *testing.T) {
	renderPage(t, "Help.tmpl", helpPage(), "/bind", "/state", "/welcome", `class="cmd cn"`)
	renderPage(t, "Headhunt.tmpl", []model.Operator{{Name: "甲", Rarity: 5, Profession: "CASTER"}}, "back_5.png")
}

func TestMatchRecruit(t *testing.T) {
	operators := []model.Operator{
		{Name: "甲", Rarity: 5, Tags: "输出", ProfessionZH: "近卫", Position: "近战位"},
		{Name: "乙", Rarity: 3, Tags: "输出 生存", ProfessionZH: "近卫", Position: "近战位"},
		{Name: "丙", Rarity: 4, Tags: "治疗", ProfessionZH: "医疗", Position: "远程位"},
	}
	names := func(list []RecruitList, tags string) string {
		for _, r := range list {
			if strings.Join(r.Tags, " ") == tags {
				var n []string
				for _, o := range r.Operators {
					n = append(n, o.Name)
				}
				return strings.Join(n, ",")
			}
		}
		return ""
	}
	list := matchRecruit([]string{"高资", "输出", "医疗"}, "", operators, nil)
	if got := names(list, "高级资深干员 输出"); got != "甲" {
		t.Errorf("高资+输出: %q", got)
	}
	// 没有高资标签时不会出现六星
	if got := names(list, "输出"); got != "乙" {
		t.Errorf("输出: %q", got)
	}
	renderPage(t, "Recruit.tmpl", list, "高级资深干员")

	jp := matchRecruit([]string{"医疗"}, "jp", operators, map[string]string{"丙": "丙"})
	if len(jp) != 0 {
		t.Errorf("日服未实装的干员应被排除: %+v", jp)
	}
}

func TestParseCalendar(t *testing.T) {
	page := `var EventData = { ["活动甲",2026,1,2,2026,1,9,2026,1,16], ["活动乙",2026,1,9,2026,1,20] }`
	m, err := parseCalendar(strings.NewReader(page))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(m["2026-01-09"]); got != "<li>结束 活动甲</li><li>开始 活动乙</li>" {
		t.Errorf("2026-01-09: %s", got)
	}
	if got := string(m["2026-01-16"]); got != "<li>关闭关卡活动甲</li>" {
		t.Errorf("2026-01-16: %s", got)
	}
	renderPage(t, "Calendar.tmpl", m, "活动甲")
	if _, err := parseCalendar(strings.NewReader("<html>502</html>")); err == nil {
		t.Error("格式错误时应返回错误")
	}
}
