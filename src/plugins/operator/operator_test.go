package operator

import (
	"arknights_bot/config"
	"arknights_bot/internal/testkit"
	"arknights_bot/utils/search"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

const user = int64(7)

// setup 准备假的 Telegram 和 Redis，并加载两个干员
func setup(t *testing.T) *testkit.Telegram {
	tg := testkit.NewTelegram(t)
	redis := testkit.NewRedis(t)
	redis.Set("operatorList", `[{"name":"阿米娅","thumbURL":"https://example.com/amiya.png"},{"name":"能天使"}]`)
	enemies := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `[]`)
	}))
	t.Cleanup(enemies.Close)
	viper.Set("api.enemy", enemies.URL)
	viper.Set("api.wiki", "https://prts.wiki/w/")
	config.Reload()
	search.SetDataNeedUpdate()

	config.Arknights.Command("operator", OperatorHandle)
	config.Arknights.Inline("干员-", InlineOperator)
	return tg
}

// 不带名字时让用户用内联搜索选干员
func TestOperatorWithoutName(t *testing.T) {
	tg := setup(t)
	testkit.Feed(t, testkit.GroupMessage(-100, user, "/operator"))
	sent := tg.Calls("sendMessage")
	if len(sent) != 1 || sent[0].Form.Get("text") != "请选择要查询的干员" {
		t.Fatalf("回复是 %q", tg.Texts())
	}
	if keyboard := sent[0].Form.Get("reply_markup"); !strings.Contains(keyboard, `"switch_inline_query_current_chat":"干员-"`) {
		t.Errorf("按钮: %s", keyboard)
	}
}

func TestOperatorNotFound(t *testing.T) {
	tg := setup(t)
	testkit.Feed(t, testkit.GroupMessage(-100, user, "/operator 不存在"))
	if !strings.Contains(tg.Texts(), "查无此人") {
		t.Errorf("回复是 %q", tg.Texts())
	}
	if len(tg.Calls("sendPhoto")) != 0 {
		t.Error("没找到干员时不应当发图")
	}
}

// 发过的干员卡片直接用缓存的 file_id 再发，输入拼音也能找到
func TestOperatorUsesCachedCard(t *testing.T) {
	tg := setup(t)
	if err := config.GoRedis.Set(config.GoRedis.Context(), "operator:v2:阿米娅", "cached-file", 0).Err(); err != nil {
		t.Fatal(err)
	}
	testkit.Feed(t, testkit.GroupMessage(-100, user, "/operator amiya"))
	photos := tg.Calls("sendPhoto")
	if len(photos) != 1 {
		t.Fatalf("应当发一张图: %v", tg.Calls(""))
	}
	form := photos[0].Form
	if form.Get("photo") != "cached-file" {
		t.Errorf("photo = %q", form.Get("photo"))
	}
	if !strings.Contains(form.Get("reply_markup"), "https://prts.wiki/w/阿米娅") {
		t.Errorf("按钮: %s", form.Get("reply_markup"))
	}
	if !strings.Contains(form.Get("reply_parameters"), `"message_id":5`) {
		t.Errorf("应当回复查询的那条消息: %s", form.Get("reply_parameters"))
	}
}

func TestInlineOperator(t *testing.T) {
	tg := setup(t)
	query := func(text string) string {
		tg.Reset()
		testkit.Feed(t, fmt.Sprintf(`{"inline_query":{"id":"q1","from":{"id":%d,"first_name":"U"},"query":%q}}`, user, text))
		answers := tg.Calls("answerInlineQuery")
		if len(answers) != 1 {
			t.Fatalf("应当应答一次: %v", tg.Calls(""))
		}
		return answers[0].Form.Get("results")
	}

	results := query("干员-阿米")
	for _, want := range []string{`"title":"阿米娅"`, `"message_text":"/operator 阿米娅"`, `"thumbnail_url":"https://example.com/amiya.png"`} {
		if !strings.Contains(results, want) {
			t.Errorf("结果里没有 %s: %s", want, results)
		}
	}
	if strings.Contains(results, "能天使") {
		t.Errorf("不应当出现别的干员: %s", results)
	}
	// 没有结果时也要应答，否则客户端会一直转圈
	if results := query("干员-不存在"); results != "[]" {
		t.Errorf("没有结果时应当返回空列表: %s", results)
	}
}
