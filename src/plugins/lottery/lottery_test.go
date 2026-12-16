package lottery

import (
	"arknights_bot/config"
	"arknights_bot/internal/testkit"
	"strings"
	"testing"
	"time"
)

const chat, user = int64(-1001234), int64(7)

// group 是一个群的抽奖数据
type group struct {
	lottery testkit.Row
	details []testkit.Row
}

func setup(t *testing.T, g *group) (*testkit.Telegram, *testkit.DB) {
	tg := testkit.NewTelegram(t)
	testkit.NewRedis(t)
	db := testkit.NewDB(t, func(query string, args []any) ([]testkit.Row, error) {
		if !strings.Contains(query, "group_lottery_detail") {
			if g.lottery == nil {
				return nil, nil
			}
			return []testkit.Row{g.lottery}, nil
		}
		column := "lottery_number"
		if strings.Contains(query, "user_number = ?") {
			column = "user_number"
		}
		for _, d := range g.details {
			if d[column] == args[1] {
				return []testkit.Row{d}, nil
			}
		}
		return nil, nil
	})
	b := config.Arknights
	b.Command("start_lottery", StartLotteryHandle)
	b.Command("join_lottery", JoinLotteryHandle)
	b.Command("lottery", LotteryHandle)
	return tg, db
}

func open(end time.Duration) testkit.Row {
	return testkit.Row{"id": "L", "status": int64(1), "end_time": time.Now().Add(end)}
}

func TestStart(t *testing.T) {
	tg, db := setup(t, &group{})
	testkit.Feed(t, testkit.GroupMessage(chat, user, "/start_lottery 2020-01-01 00:00:00"))
	if !strings.Contains(tg.Texts(), "必须晚于当前时间") || db.Execs() != "" {
		t.Errorf("过去的时间不应开启: %s", tg.Texts())
	}
	tg.Reset()
	testkit.Feed(t, testkit.GroupMessage(chat, user, "/start_lottery 2099-01-02 03:04:05"))
	calls := tg.Calls("sendMessage")
	if len(calls) != 1 || calls[0].Form.Get("parse_mode") != "MarkdownV2" {
		t.Fatalf("应发出带格式的公告: %v", calls)
	}
	text := calls[0].Form.Get("text")
	if !strings.Contains(text, "*抽奖活动已开启*") || !strings.Contains(text, "`/join_lottery [1-100]`") || !strings.Contains(text, `2099\-01\-02`) {
		t.Errorf("公告格式错误:\n%s", text)
	}
	if !strings.Contains(db.Execs(), "INSERT INTO `group_lottery`") {
		t.Errorf("没有保存: %s", db.Execs())
	}
}

func TestJoin(t *testing.T) {
	taken := []testkit.Row{{"id": "d", "user_number": int64(8), "lottery_number": int64(5)}}
	for _, tc := range []struct {
		name, args, want string
		g                group
		saved            bool
	}{
		{"没有抽奖", "5", "暂无正在进行", group{}, false},
		{"已过截止时间", "6", "已停止报名", group{lottery: open(-time.Minute)}, false},
		{"号码越界", "101", "不合法", group{lottery: open(time.Hour)}, false},
		{"号码被占", "5", "已被其他用户选择", group{open(time.Hour), taken}, false},
		{"成功", "6", "参与成功", group{open(time.Hour), taken}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tg, db := setup(t, &tc.g)
			testkit.Feed(t, testkit.GroupMessage(chat, user, "/join_lottery "+tc.args))
			if !strings.Contains(tg.Texts(), tc.want) {
				t.Errorf("提示 %q，期望包含 %q", tg.Texts(), tc.want)
			}
			if saved := strings.Contains(db.Execs(), "INSERT"); saved != tc.saved {
				t.Errorf("是否保存 = %v", saved)
			}
		})
	}
}

// 每个号码都有人选时，一轮也只能有一个中奖者
func TestDrawOneWinner(t *testing.T) {
	g := &group{lottery: open(time.Hour)}
	for i := int64(1); i <= maxNumber; i++ {
		g.details = append(g.details, testkit.Row{"id": "d", "user_name": "a_b", "user_number": i, "lottery_number": i, "status": int64(0)})
	}
	tg, db := setup(t, g)
	testkit.Feed(t, testkit.GroupMessage(chat, user, "/lottery"))
	if n := strings.Count(db.Execs(), "set status = 1"); n != 1 {
		t.Errorf("中奖 %d 人", n)
	}
	if !strings.Contains(tg.Texts(), `恭喜 [a\_b]`) {
		t.Errorf("结果: %s", tg.Texts())
	}
}
