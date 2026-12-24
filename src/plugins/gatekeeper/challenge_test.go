package gatekeeper

import (
	"bytes"
	"html/template"
	"strings"
	"testing"

	"arknights_bot/utils/model"
)

// sample 是一道固定的题：1 号在第一行第三格朝右，2 号在第二行第二格朝上，3 号在右下角朝左
func sample() challenge {
	return challenge{Deploys: []deployment{
		{Name: "甲", Avatar: "a.png", Tile: 2, Facing: facingRight},
		{Name: "乙", Avatar: "b.png", Tile: 5, Facing: facingUp},
		{Name: "丙", Avatar: "c.png", Tile: 11, Facing: facingLeft},
	}}
}

func TestChallengeClicks(t *testing.T) {
	ch := sample()
	steps := []struct {
		choice string
		want   clickResult
	}{
		{"up", clickIgnored},     // 还没选格子就点朝向
		{"t2", clickProgress},    // 1 号的格子
		{"t2", clickIgnored},     // 该选朝向时又点了格子
		{"right", clickProgress}, // 1 号的朝向
		{"t5", clickProgress},
		{"down", clickWrong}, // 2 号朝上，点错后从 1 号重新开始
		{"t5", clickWrong},   // 现在该点 1 号的格子
		{"t2", clickProgress},
		{"right", clickProgress},
		{"t5", clickProgress},
		{"up", clickProgress},
		{"t11", clickProgress},
		{"left", clickPassed},
		{"t0", clickIgnored}, // 做完以后的点击不起作用
	}
	for i, step := range steps {
		if got := ch.click(step.choice); got != step.want {
			t.Fatalf("第 %d 步点 %s：结果 %d，应为 %d", i+1, step.choice, got, step.want)
		}
	}
	if ch.Mistakes != 2 {
		t.Errorf("点错 %d 次，应为 2 次", ch.Mistakes)
	}
}

func TestChallengeFailsAfterTooManyMistakes(t *testing.T) {
	ch := sample()
	for i := 0; i < maxMistakes; i++ {
		if got := ch.click("t0"); got != clickWrong {
			t.Fatalf("第 %d 次点错：结果 %d", i+1, got)
		}
	}
	if got := ch.click("t0"); got != clickFailed {
		t.Errorf("机会用完后应失败，结果 %d", got)
	}
}

func TestNewChallenge(t *testing.T) {
	operators := []model.Operator{{Name: "甲", Avatar: "a"}, {Name: "乙", Avatar: "b"}, {Name: "丙", Avatar: "c"}}
	for i := 0; i < 200; i++ {
		ch := newChallenge(operators)
		tiles := map[int]bool{}
		for _, d := range ch.Deploys {
			if d.Tile < 0 || d.Tile >= fieldRows*fieldCols || tiles[d.Tile] {
				t.Fatalf("格子越界或重复: %+v", ch.Deploys)
			}
			tiles[d.Tile] = true
			if facingEmoji[d.Facing] == "" {
				t.Fatalf("朝向不对: %+v", d)
			}
		}
		if len(ch.Deploys) != 3 || ch.Deploys[0].Name != "甲" {
			t.Fatalf("干员不对: %+v", ch.Deploys)
		}
	}
}

func TestChallengeButtons(t *testing.T) {
	ch := sample()
	data := func(choice string) string { return "x," + choice }

	rows := ch.buttons(data)
	if len(rows) != fieldRows || len(rows[0]) != fieldCols {
		t.Fatalf("格子按钮应和地图一样排布: %d 行", len(rows))
	}
	// 按钮上不能看出哪一格是答案
	for _, row := range rows {
		for _, button := range row {
			if button.Text != "⬜" {
				t.Errorf("没部署过的格子都应是空白: %s", button.Text)
			}
		}
	}
	if got := *rows[1][2].CallbackData; got != "x,t6" {
		t.Errorf("第二行第三格的回调: %s", got)
	}

	ch.click("t2")
	rows = ch.buttons(data)
	if len(rows) != 3 || *rows[0][0].CallbackData != "x,up" || *rows[1][0].CallbackData != "x,left" ||
		*rows[1][1].CallbackData != "x,right" || *rows[2][0].CallbackData != "x,down" {
		t.Errorf("方向按钮: %+v", rows)
	}

	ch.click("right")
	if rows = ch.buttons(data); rows[0][2].Text != "🔷" {
		t.Errorf("部署好的格子应有标记: %s", rows[0][2].Text)
	}
}

func TestFieldText(t *testing.T) {
	want := "⬜⬜1️⃣⬜\n⬜2️⃣⬜⬜\n⬜⬜⬜3️⃣\n朝向： 1️⃣➡️ 2️⃣⬆️ 3️⃣⬅️"
	if got := sample().fieldText(); got != want {
		t.Errorf("文字题面:\n%s\n应为:\n%s", got, want)
	}
}

// 题面图的模板能渲染，每位干员的头像、顺序和朝向都在
func TestVerifyTemplate(t *testing.T) {
	tpl, err := template.ParseFiles("../../../template/Verify.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, sample().field()); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	if n := strings.Count(html, `class="tile`); n != fieldRows*fieldCols {
		t.Errorf("格子数 %d", n)
	}
	for _, want := range []string{`src="a.png"`, `class="order">2<`, `class="arrow up"`, `class="arrow left"`, `class="arrow right"`} {
		if !strings.Contains(html, want) {
			t.Errorf("缺少 %s", want)
		}
	}
}
