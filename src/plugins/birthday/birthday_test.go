package birthday

import (
	"arknights_bot/internal/testkit"
	"arknights_bot/utils/media"
	"strings"
	"testing"
	"time"
)

// setDate 把生日推送看到的"今天"固定成某一天
func setDate(t *testing.T, month time.Month, day int) {
	now = func() time.Time { return time.Date(2026, month, day, 8, 0, 0, 0, time.Local) }
	t.Cleanup(func() { now = time.Now })
}

// 两个干员同一天生日、三个群开启了推送：立绘只下载一次、只上传一次，后面的群用 file_id 发
func TestBirthdayUploadsOnce(t *testing.T) {
	setDate(t, time.March, 5)
	tg := testkit.NewTelegram(t)
	tg.Reply = func(call testkit.Call) string {
		if call.Method != "sendMediaGroup" {
			return ""
		}
		return `{"ok":true,"result":[{"message_id":1,"photo":[{"file_id":"small-1"},{"file_id":"big-1"}]},{"message_id":2,"photo":[{"file_id":"small-2"},{"file_id":"big-2"}]}]}`
	}
	redis := testkit.NewRedis(t)
	redis.Set("birthday:3月5日",
		`[{"name":"甲","skins":[{"url":"u1"}]},{"name":"乙","skins":[{"url":"u2"}]},{"name":"没有立绘"},{"name":"下载失败","skins":[{"url":"bad"}]}]`)
	testkit.NewDB(t, func(string, []any) ([]testkit.Row, error) {
		return []testkit.Row{{"group_number": int64(-1)}, {"group_number": int64(-2)}, {"group_number": int64(-3)}}, nil
	})
	downloads := 0
	getImage = func(url string) []byte {
		downloads++
		if url == "bad" {
			return nil
		}
		return []byte("图片" + url)
	}
	t.Cleanup(func() { getImage = media.GetImg })

	Birthday()

	if downloads != 3 {
		t.Errorf("下载了 %d 次，应为 3 次（每张立绘一次）", downloads)
	}
	albums := tg.Calls("sendMediaGroup")
	if len(albums) != 3 {
		t.Fatalf("应当给 3 个群各发一次，实际 %d 次", len(albums))
	}
	first := albums[0].Form.Get("media")
	if !strings.Contains(first, "今天是甲、乙的生日") || !strings.Contains(first, "attach://") {
		t.Errorf("第一个群应当上传图片并带上说明: %s", first)
	}
	for _, album := range albums[1:] {
		got := album.Form.Get("media")
		if !strings.Contains(got, `"big-1"`) || !strings.Contains(got, `"big-2"`) || strings.Contains(got, "attach://") {
			t.Errorf("后面的群应当直接用 file_id: %s", got)
		}
	}
}

func TestBirthdayNobody(t *testing.T) {
	tg := testkit.NewTelegram(t)
	testkit.NewRedis(t)
	testkit.NewDB(t, func(string, []any) ([]testkit.Row, error) {
		return []testkit.Row{{"group_number": int64(-1)}}, nil
	})
	setDate(t, time.March, 5)
	Birthday()
	if calls := tg.Calls(""); len(calls) != 0 {
		t.Errorf("没人过生日时不应当发消息: %v", calls)
	}
}
