package system

import (
	"arknights_bot/config"
	"arknights_bot/internal/testkit"
	"context"
	"strings"
	"testing"
)

const chat, user = int64(-1001234), int64(7)

// 没有群记录时也要真正生效：先登记再修改
func TestToggleWithoutRecord(t *testing.T) {
	tg := testkit.NewTelegram(t)
	testkit.NewRedis(t)
	db := testkit.NewDB(t, nil)
	config.Arknights.Command("news", NewsHandle)
	testkit.Feed(t, testkit.GroupMessage(chat, user, "/news"))
	execs := db.Execs()
	if !strings.Contains(execs, "INSERT INTO `group_joined`") || !strings.Contains(execs, "-1001234") {
		t.Errorf("没有登记群: %s", execs)
	}
	if !strings.Contains(execs, "UPDATE `group_joined` SET `news`=?") {
		t.Errorf("没有修改设置: %s", execs)
	}
	if !strings.Contains(tg.Texts(), "动态推送已开启") {
		t.Error(tg.Texts())
	}
}

func TestToggleOff(t *testing.T) {
	tg := testkit.NewTelegram(t)
	testkit.NewRedis(t)
	db := testkit.NewDB(t, func(string, []any) ([]testkit.Row, error) {
		return []testkit.Row{{"id": "g", "group_number": chat, "birthday": int64(1)}}, nil
	})
	config.Arknights.Command("birthday", BirthdayHandle)
	testkit.Feed(t, testkit.GroupMessage(chat, user, "/birthday"))
	if strings.Contains(db.Execs(), "INSERT") || !strings.Contains(tg.Texts(), "生日推送已关闭") {
		t.Errorf("%s\n%s", db.Execs(), tg.Texts())
	}
}

func TestQuizOffBlocksEveryMode(t *testing.T) {
	tg := testkit.NewTelegram(t)
	testkit.NewRedis(t)
	config.GoRedis.Set(context.Background(), "quiz:-1001234", "off", 0)
	config.Arknights.Command("quiz", QuizHandle)
	for _, args := range []string{"", " h", " ex", " vc", " vj"} {
		tg.Reset()
		testkit.Feed(t, testkit.GroupMessage(chat, user, "/quiz"+args))
		if !strings.Contains(tg.Texts(), "功能已关闭") || len(tg.Calls("sendPoll"))+len(tg.Calls("sendVoice")) != 0 {
			t.Errorf("/quiz%s 没有被关闭: %s", args, tg.Texts())
		}
	}
}
