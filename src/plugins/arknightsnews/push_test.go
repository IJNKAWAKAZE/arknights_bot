package arknightsnews

import (
	"arknights_bot/config"
	"arknights_bot/internal/testkit"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/viper"
)

func item(id string, age time.Duration, pics int) string {
	var list []string
	for i := 0; i < pics; i++ {
		list = append(list, `{"url":"http://img/a.png","height":10,"width":10}`)
	}
	return fmt.Sprintf(`{"id_str":%q,"type":"DYNAMIC_TYPE_DRAW","modules":{"module_author":{"pub_ts":%d},"module_dynamic":{"major":{"opus":{"summary":{"text":"动态%s"},"pics":[%s]}}}}}`,
		id, time.Now().Add(-age).Unix(), id, strings.Join(list, ","))
}

// setup 返回假 Telegram 和可修改的动态列表
func setup(t *testing.T) (*testkit.Telegram, *[]string) {
	items := &[]string{}
	buvidCookie = ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"code":0,"data":{"items":[%s]}}`, strings.Join(*items, ","))
	}))
	t.Cleanup(srv.Close)
	for _, key := range []string{"api.bilibili_buvid", "api.bilibili_register_buvid", "api.bilibili_dynamic"} {
		viper.Set(key, srv.URL)
	}
	config.Reload()
	tg := testkit.NewTelegram(t)
	testkit.NewRedis(t)
	testkit.NewDB(t, func(string, []any) ([]testkit.Row, error) {
		return []testkit.Row{{"group_number": int64(-1)}, {"group_number": int64(-2)}}, nil
	})
	old := getImage
	getImage = func(string) []byte { return []byte("png") }
	t.Cleanup(func() { getImage = old })
	return tg, items
}

func TestPushesEveryNewDynamicInOrder(t *testing.T) {
	tg, items := setup(t)
	*items = []string{item("3", time.Second, 0), item("2", time.Minute, 1), item("1", 48*time.Hour, 0)}
	BilibiliNews()
	texts := tg.Texts()
	if strings.Contains(texts, "动态1") {
		t.Error("过旧的动态不应推送")
	}
	if i, j := strings.Index(texts, "动态2"), strings.Index(texts, "动态3"); i < 0 || j < i {
		t.Errorf("两条新动态都要按先后顺序推送:\n%s", texts)
	}
	tg.Reset()
	BilibiliNews()
	if n := len(tg.Calls("")); n != 0 {
		t.Errorf("不应重复推送，实际 %d 次请求", n)
	}
}

func TestRetryOnlyFailedGroup(t *testing.T) {
	tg, items := setup(t)
	*items = []string{item("1", time.Second, 0)}
	down := true
	tg.Reply = func(c testkit.Call) string {
		if down && c.Form.Get("chat_id") == "-2" {
			return testkit.Fail(502, "Bad Gateway")
		}
		return ""
	}
	BilibiliNews()
	tg.Reset()
	down = false
	BilibiliNews()
	if calls := tg.Calls("sendMessage"); len(calls) != 1 || calls[0].Form.Get("chat_id") != "-2" {
		t.Errorf("只应重发给失败的群: %v", calls)
	}
	tg.Reset()
	BilibiliNews()
	if len(tg.Calls("")) != 0 {
		t.Error("成功后不应再发")
	}
}

func TestImageDownloadFailure(t *testing.T) {
	tg, items := setup(t)
	*items = []string{item("1", time.Second, 2)}
	getImage = func(string) []byte { return nil }
	BilibiliNews()
	if len(tg.Calls("")) != 0 {
		t.Error("图片没下载到时应等下一轮")
	}
	for i := 0; i < maxAttempts; i++ {
		BilibiliNews()
	}
	if n := len(tg.Calls("sendMessage")); n != 2 {
		t.Errorf("多次失败后应只发文字，实际 %d 条", n)
	}
}

func TestRejectedImagesFallBack(t *testing.T) {
	tg, items := setup(t)
	*items = []string{item("1", time.Second, 2)}
	tg.Reply = func(c testkit.Call) string {
		if c.Method == "sendMediaGroup" && strings.Contains(c.Form.Get("media"), `"photo"`) {
			return testkit.Fail(400, "Bad Request: PHOTO_INVALID_DIMENSIONS")
		}
		return ""
	}
	BilibiliNews()
	if !strings.Contains(tg.Texts(), `"document"`) {
		t.Errorf("应改为文件发送:\n%s", tg.Texts())
	}
}

func TestLargeAlbum(t *testing.T) {
	tg, items := setup(t)
	*items = []string{item("1", time.Second, 11)}
	BilibiliNews()
	if n := len(tg.Calls("sendMediaGroup")); n != 4 {
		t.Errorf("11 张图、两个群应发 4 个相册，实际 %d", n)
	}
	for n, want := range map[int][]int{2: {2}, 10: {10}, 11: {9, 2}, 18: {10, 8}, 21: {10, 9, 2}} {
		if got := albums(n); !slices.Equal(got, want) {
			t.Errorf("albums(%d) = %v，期望 %v", n, got, want)
		}
	}
}

func TestClip(t *testing.T) {
	if got := clip("ab😀c", 4); got != "ab😀......" {
		t.Error(got)
	}
	if got := clip("ab😀", 4); got != "ab😀" {
		t.Error(got)
	}
}

// buvid 申请一次后反复使用；接口报错后下次重新申请
func TestBuvidIsReused(t *testing.T) {
	setup(t)
	requests := map[string]int{}
	code := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests[r.URL.Path]++
		switch r.URL.Path {
		case "/buvid":
			fmt.Fprint(w, `{"code":0,"data":{"b_3":"B3","b_4":"B4"}}`)
		case "/dynamic":
			if r.Header.Get("Cookie") != "buvid3=B3; buvid4=B4" {
				t.Errorf("Cookie = %q", r.Header.Get("Cookie"))
			}
			fmt.Fprintf(w, `{"code":%d,"data":{"items":[]}}`, code)
		default:
			fmt.Fprint(w, `{"code":0}`)
		}
	}))
	t.Cleanup(srv.Close)
	viper.Set("api.bilibili_buvid", srv.URL+"/buvid")
	viper.Set("api.bilibili_register_buvid", srv.URL+"/register")
	viper.Set("api.bilibili_dynamic", srv.URL+"/dynamic")
	config.Reload()
	check := func(step string, buvid, register, dynamic int) {
		t.Helper()
		if requests["/buvid"] != buvid || requests["/register"] != register || requests["/dynamic"] != dynamic {
			t.Errorf("%s: 请求次数 %v", step, requests)
		}
	}

	BilibiliNews()
	BilibiliNews()
	BilibiliNews()
	check("连续三次轮询", 1, 1, 3)

	code = -352 // 被风控
	BilibiliNews()
	code = 0
	BilibiliNews()
	check("报错后重新申请", 2, 2, 5)
}
