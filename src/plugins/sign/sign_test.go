package sign

import (
	"arknights_bot/config"
	"arknights_bot/internal/testkit"
	"arknights_bot/plugins/skland"
	"arknights_bot/utils/model"
	"context"
	"errors"
	"strings"
	"testing"
)

const user = int64(7)

// fakeData 是假数据库里的内容
type fakeData struct {
	players  []testkit.Row // 绑定的角色
	autoSign bool          // 是否已开启自动签到
}

func twoPlayers() []testkit.Row {
	return []testkit.Row{
		{"uid": "100", "player_name": "甲", "server_name": "官服"},
		{"uid": "200", "player_name": "乙", "server_name": "B服"},
	}
}

// setup 准备假的 Telegram、数据库和森空岛。results 是各角色（按 uid）的签到结果：
// "ok" 签到成功，"signed" 今天已经签过，其他情况签到失败。
func setup(t *testing.T, data *fakeData, results map[string]string) (*testkit.Telegram, *testkit.DB) {
	tg := testkit.NewTelegram(t)
	testkit.NewRedis(t)
	db := testkit.NewDB(t, func(query string, args []any) ([]testkit.Row, error) {
		switch {
		case strings.Contains(query, "from user_sign"):
			if data.autoSign {
				return []testkit.Row{{"user_number": user}}, nil
			}
			return nil, nil
		case strings.Contains(query, "from user_player") && strings.Contains(query, "uid = ?"):
			for _, player := range data.players {
				if player["uid"] == args[1] {
					return []testkit.Row{player}, nil
				}
			}
			return nil, nil
		case strings.Contains(query, "from user_player"):
			return data.players, nil
		case strings.Contains(query, "user_account"):
			if len(data.players) == 0 {
				return nil, nil
			}
			return []testkit.Row{{"id": "a1", "user_number": user, "hypergryph_token": "hg", "skland_cred": "cred", "server_name": "国服"}}, nil
		}
		return nil, nil
	})
	config.Arknights.Command("sign", SignHandle)
	config.Arknights.Callback("sign", SignPlayer)

	signGamePlayer = func(uid string, account skland.Account, _ string) (string, bool, error) {
		if account.Hypergryph.Token != "hg" || account.Skland.Cred != "cred" {
			t.Errorf("签到用的账号不对: %+v", account)
		}
		switch results[uid] {
		case "ok":
			return "龙门币*500", false, nil
		case "signed":
			return "", true, nil
		}
		return "", false, errors.New("token已失效")
	}
	t.Cleanup(func() { signGamePlayer = skland.SignGamePlayer })
	return tg, db
}

func TestSignSinglePlayer(t *testing.T) {
	cases := map[string]string{
		"ok":     "角色 甲 签到成功!\n今日奖励：龙门币*500",
		"signed": "角色 甲 今天已经签到过了",
		"fail":   "角色 甲 签到失败！\n失败原因:token已失效",
	}
	for result, want := range cases {
		data := &fakeData{players: twoPlayers()[:1]}
		tg, _ := setup(t, data, map[string]string{"100": result})
		testkit.Feed(t, testkit.PrivateMessage(user, "/sign"))
		if !strings.Contains(tg.Texts(), want) {
			t.Errorf("%s: 回复是 %q", result, tg.Texts())
		}
	}
}

func TestSignNeedsBinding(t *testing.T) {
	tg, _ := setup(t, &fakeData{}, nil)
	testkit.Feed(t, testkit.PrivateMessage(user, "/sign"))
	if !strings.Contains(tg.Texts(), "未查询到绑定账号") {
		t.Errorf("回复是 %q", tg.Texts())
	}
}

// 绑定了多个角色时先让用户选，点哪个签哪个
func TestSignChoosesPlayer(t *testing.T) {
	tg, _ := setup(t, &fakeData{players: twoPlayers()}, map[string]string{"200": "ok"})
	testkit.Feed(t, testkit.PrivateMessage(user, "/sign"))
	sent := tg.Calls("sendMessage")
	if len(sent) != 1 || sent[0].Form.Get("text") != "请选择要签到的角色" {
		t.Fatalf("应当先让用户选择角色: %q", tg.Texts())
	}
	keyboard := sent[0].Form.Get("reply_markup")
	if !strings.Contains(keyboard, "甲(官服)") || !strings.Contains(keyboard, "乙(B服)") {
		t.Errorf("按钮: %s", keyboard)
	}

	tg.Reset()
	testkit.Feed(t, testkit.Click(user, user, "sign,200,@7"))
	if !strings.Contains(tg.Texts(), "角色 乙 签到成功") {
		t.Errorf("回复是 %q", tg.Texts())
	}
}

// 别人点不了签到按钮
func TestSignButtonBelongsToUser(t *testing.T) {
	tg, _ := setup(t, &fakeData{players: twoPlayers()}, map[string]string{"200": "ok"})
	testkit.Feed(t,
		testkit.Click(user, 8, "sign,200,@7"), // 新格式按钮
		testkit.Click(user, 8, "sign,7,200"),  // 升级前发出的旧按钮
	)
	if strings.Contains(tg.Texts(), "签到成功") {
		t.Errorf("别人点按钮不应当签到: %q", tg.Texts())
	}

	// 本人点旧按钮仍然有效
	testkit.Feed(t, testkit.Click(user, user, "sign,7,200"))
	if !strings.Contains(tg.Texts(), "角色 乙 签到成功") {
		t.Errorf("回复是 %q", tg.Texts())
	}
}

func TestAutoSignSettings(t *testing.T) {
	data := &fakeData{players: twoPlayers()}
	tg, db := setup(t, data, nil)
	send := func(command, wantText, wantSQL string) {
		t.Helper()
		tg.Reset()
		before := len(db.Execs())
		testkit.Feed(t, testkit.PrivateMessage(user, command))
		if !strings.Contains(tg.Texts(), wantText) {
			t.Errorf("%s: 回复是 %q", command, tg.Texts())
		}
		if written := db.Execs()[before:]; !strings.Contains(written, wantSQL) {
			t.Errorf("%s: 数据库写入是 %q", command, written)
		}
	}

	send("/sign notify_fail", "请先开启自动签到", "")
	send("/sign auto", "开启自动签到成功", "user_sign")
	data.autoSign = true
	send("/sign auto", "已开启自动签到", "")
	send("/sign notify_fail", "签到通知模式已设置为：仅失败时通知", "update user_sign set notify_mode = ?, update_time = ? where user_number = ? [1 ")
	send("/sign notify_success", "仅成功时通知", "[2 ")
	send("/sign notify_all", "全部通知", "[0 ")
	send("/sign abc", "未知的签到指令参数", "")
	send("/sign stop", "已关闭自动签到", "delete from user_sign")
}

// 已经解绑的用户也要能关掉自动签到
func TestStopAutoSignWithoutBinding(t *testing.T) {
	tg, db := setup(t, &fakeData{}, nil)
	testkit.Feed(t, testkit.PrivateMessage(user, "/sign stop"))
	if !strings.Contains(tg.Texts(), "已关闭自动签到") || !strings.Contains(db.Execs(), "delete from user_sign") {
		t.Errorf("回复 %q，写入 %q", tg.Texts(), db.Execs())
	}
}

// 自动签到按通知模式决定哪些结果要通知用户。三个角色分别是：成功、已签到、失败。
func TestAutoSignNotifyModes(t *testing.T) {
	players := append(twoPlayers(), testkit.Row{"uid": "300", "player_name": "丙"})
	results := map[string]string{"100": "ok", "200": "signed", "300": "fail"}
	want := map[int]string{
		0: "甲 签到成功 / 乙 今天已经签到过了 / 丙 签到失败", // 全部通知
		1: "丙 签到失败",                       // 仅失败时通知
		2: "甲 签到成功",                       // 仅成功时通知
	}
	for mode, expected := range want {
		setup(t, &fakeData{players: players}, results)
		var notified []string
		messages := 0
		notify := func(id int64, text string) {
			if id != user {
				t.Errorf("通知发给了 %d", id)
			}
			messages++
			// 一条消息里每个角色一段，只留 "甲 签到成功" 这样的开头，方便比较
			for _, result := range strings.Split(text, "\n\n") {
				result = strings.TrimPrefix(result, "角色 ")
				result, _, _ = strings.Cut(result, "!")
				notified = append(notified, result)
			}
		}
		err := signUser(context.Background(), model.UserSign{UserNumber: user, NotifyMode: mode}, signGamePlayer, notify)
		if err != nil {
			t.Fatal(err)
		}
		if messages != 1 {
			t.Errorf("通知模式 %d: 发了 %d 条消息，应当合成 1 条", mode, messages)
		}
		if got := strings.Join(notified, " / "); got != expected {
			t.Errorf("通知模式 %d: 通知了 %q，应为 %q", mode, got, expected)
		}
	}
}

// 停止后不再给剩下的角色签到
func TestAutoSignStops(t *testing.T) {
	setup(t, &fakeData{players: twoPlayers()}, map[string]string{"100": "ok", "200": "ok"})
	ctx, cancel := context.WithCancel(context.Background())
	signed := 0
	signOnce := func(string, skland.Account, string) (string, bool, error) {
		signed++
		cancel()
		return "", false, nil
	}
	err := signUser(ctx, model.UserSign{UserNumber: user}, signOnce, func(int64, string) {})
	if !errors.Is(err, context.Canceled) || signed != 1 {
		t.Errorf("signed = %d, err = %v", signed, err)
	}
}
