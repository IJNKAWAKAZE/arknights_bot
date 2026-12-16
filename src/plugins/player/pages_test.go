package player

import (
	"arknights_bot/plugins/skland"
	"arknights_bot/utils/model"
	"bytes"
	"encoding/json"
	"html/template"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

const playerJSON = `{
 "status":{"uid":"1","name":"博士","level":120,"registerTs":1556668800,"mainStageProgress":"main_01","secretary":{"charId":"char_a","skinId":"char_a#1"}},
 "assistChars":[{"charId":"char_a","skinId":"char_a#1","level":90,"evolvePhase":2,"equip":{"id":"eq1","level":3}}],
 "chars":[
  {"charId":"char_a","skinId":"char_a#1","level":90,"evolvePhase":2,"skills":[{"id":"s1","specializeLevel":3}]},
  {"charId":"char_b","skinId":"char_b#1","level":40,"evolvePhase":0},
  {"charId":"char_1001_amiya2","skinId":"char_1001_amiya2#2","level":80,"evolvePhase":2}],
 "charInfoMap":{"char_a":{"name":"甲","rarity":5,"profession":"CASTER"},"char_b":{"name":"乙","rarity":3,"profession":"MEDIC"},"char_1001_amiya2":{"name":"阿米娅","rarity":4,"profession":"WARRIOR"}},
 "equipmentInfoMap":{"eq1":{"typeIcon":"spc-x"}},
 "stageInfoMap":{"main_01":{"code":"1-1"}},
 "building":{
  "manufactures":[{"level":3,"formulaId":"4","capacity":20,"complete":2,"speed":1.25,"chars":[{"charId":"char_a","ap":8640000}]},{"level":1,"formulaId":"999","capacity":20}],
  "tradings":[{"level":3,"strategy":"O_GOLD","stockLimit":10,"chars":[{"charId":"char_b","ap":0}]}],
  "powers":[{"level":3}],"dormitories":[{"level":5,"comfort":5000}],
  "meeting":{"level":3,"clue":{"board":["RHODES","RHINE"]}},"hire":{"level":3},
  "training":{"level":3,"trainee":{"charId":"char_a","ap":10,"targetSkill":5}},
  "labor":{"value":10,"maxValue":200},"control":{"level":5}}}`

const cultivateJSON = `{"characters":[
  {"id":"char_a","level":90,"evolvePhase":2,"mainSkillLevel":7,"skills":[{"id":"s1","level":3},{"id":"s2","level":0}],"equips":[{"id":"eq1","level":3},{"id":"eq1","level":0}]},
  {"id":"char_b","level":40,"mainSkillLevel":4}],
 "items":[{"id":"i2","count":"23456"},{"id":"i1","count":"7"},{"id":"i3","count":"0"}]}`

func samples(t *testing.T) (*skland.PlayerData, *skland.PlayerCultivate, []model.Operator) {
	t.Helper()
	data, cultivate := new(skland.PlayerData), new(skland.PlayerCultivate)
	if err := json.Unmarshal([]byte(playerJSON), data); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(cultivateJSON), cultivate); err != nil {
		t.Fatal(err)
	}
	var operators []model.Operator
	for _, o := range []struct {
		name   string
		rarity int
	}{{"甲", 5}, {"丙", 5}, {"乙", 3}, {"阿米娅", 4}, {"阿米娅(近卫)", 4}, {"阿米娅(医疗)", 4}} {
		operators = append(operators, model.Operator{Name: o.name, Rarity: o.rarity})
	}
	return data, cultivate, operators
}

// renderPage 用真实模板渲染，模板与数据结构不匹配时会在这里失败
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

func TestBoxPages(t *testing.T) {
	data, cultivate, operators := samples(t)

	box, err := buildBox(data, "all")
	if err != nil || len(box.Chars) != 3 || box.Chars[0].Name != "甲" || box.Chars[1].Name != "阿米娅(近卫)" {
		t.Errorf("box all: %+v %v", box, err)
	}
	if box, _ := buildBox(data, ""); len(box.Chars) != 1 {
		t.Errorf("默认应只显示六星: %+v", box)
	}
	if _, err := buildBox(data, "1"); err == nil {
		t.Error("没有符合的干员时应返回错误")
	}
	renderPage(t, "Box.tmpl", box, "Dr 博士", "甲")

	detail := buildBoxDetail(data, cultivate, "")
	if len(detail) != 1 || detail[0].Skills[0].Level != 10 || detail[0].Skills[1].Level != 7 || len(detail[0].Equips) != 1 {
		t.Errorf("box_detail: %+v", detail)
	}
	renderPage(t, "BoxDetail.tmpl", detail, "LV90", "LV10")

	missing, err := buildMissing(data, operators, "")
	if err != nil || len(missing.Chars) != 1 || missing.Chars[0].Name != "丙" {
		t.Errorf("missing: %+v %v", missing, err)
	}
	renderPage(t, "Missing.tmpl", missing, "丙")

	summary := buildBoxSummary(data, cultivate, operators)
	if summary.Star6CharCnt != "1/2" || summary.AllSkill10Cnt != 1 || summary.AllEquipStage3Cnt != 1 {
		t.Errorf("box_summary: %+v", summary)
	}
	renderPage(t, "BoxSummary.tmpl", summary, "Dr 博士", "1/2")
}

func TestBasePage(t *testing.T) {
	data, _, _ := samples(t)
	base := buildBase(data) // 含未收录配方和越界的专精技能，不应 panic
	if base.Manufactures[0].Total != 10 || base.Manufactures[0].Item != "赤金" || base.Powers[0].Power != 270 {
		t.Errorf("base: %+v", base)
	}
	if got := base.Meeting.Board; len(got) != 2 || got[0] != 1 || got[1] != 7 {
		t.Errorf("线索板: %v", got)
	}
	renderPage(t, "Base.tmpl", base, "赤金", "贵金属订单")
}

func TestDepotPage(t *testing.T) {
	_, cultivate, _ := samples(t)
	items := buildDepot(cultivate, map[string]ItemTable{"i1": {"源岩", 1}, "i2": {"龙门币", 2}})
	if len(items) != 2 || items[0].Name != "源岩" || items[1].Count != "2万" {
		t.Errorf("depot: %+v", items)
	}
	renderPage(t, "Depot.tmpl", items, "2万")
}

func TestCardPage(t *testing.T) {
	data, _, _ := samples(t)
	card := PlayerCard{Name: "博士", AssistChars: data.AssistChars, NationList: []Nation{{"rhodes", 1}, {"yan", 0}, {"rim", -1}}}
	renderPage(t, "Card.tmpl", card, "博士", "rhodes.png")
}

func TestGachaExport(t *testing.T) {
	raw, err := gachaWorkbook([]model.UserGacha{{PoolName: "池子", CharName: "甲", Rarity: 5, Ts: 1700000000}})
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if v, _ := f.GetCellValue("Sheet1", "C2"); v != "6" {
		t.Errorf("星级应为 6，得到 %q", v)
	}
}

func TestParams(t *testing.T) {
	for arg, ok := range map[string]bool{"": true, "all": true, "5,6": true, "7": false, "5,": false, "x": false} {
		if (checkRarityList(arg) == "") != ok {
			t.Errorf("checkRarityList(%q) 结果不符", arg)
		}
	}
	for arg, ok := range map[string]bool{"": true, "5": true, "5,6": false, "all": false} {
		if (checkRarity(arg) == "") != ok {
			t.Errorf("checkRarity(%q) 结果不符", arg)
		}
	}
}

func TestGachaPage(t *testing.T) {
	avatar := func(name string) string { return "/avatar/" + name }
	// 从新到旧：第 5 抽、第 3 抽出六星
	records := []model.UserGacha{
		{PoolName: "池子", CharName: "丙", Rarity: 5, Ts: 5},
		{PoolName: "池子", CharName: "乙", Rarity: 3, Ts: 4},
		{PoolName: "池子", CharName: "甲", Rarity: 5, Ts: 3},
		{PoolName: "池子", CharName: "乙", Rarity: 3, Ts: 2},
		{PoolName: "池子", CharName: "乙", Rarity: 2, Ts: 1},
	}
	g := buildGacha(records, []model.PoolCount{{PoolName: "池子", PoolCount: 5}}, "博士", avatar)
	if g.Total != 5 || g.Star6 != 2 || g.Avg6 != 2.5 || g.BegTime != 1 || g.EndTime != 5 {
		t.Errorf("gacha: %+v", g)
	}
	if len(g.Star6Info) != 2 || g.Star6Info[0].Name != "丙" || g.Star6Info[0].Count != 2 || g.Star6Info[1].Count != 3 {
		t.Errorf("六星统计: %+v", g.Star6Info)
	}
	renderPage(t, "Gacha.tmpl", g, "共5抽", "花费3抽", "/avatar/")
	// 还没有抽到六星时也要能出图
	renderPage(t, "Gacha.tmpl", buildGacha(records[3:], nil, "博士", avatar), "共2抽")
}
