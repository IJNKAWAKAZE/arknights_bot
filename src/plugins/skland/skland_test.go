package skland

import (
	"arknights_bot/internal/testkit"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeServer 是假的森空岛和鹰角服务器。handle 按"方法 路径"返回 HTTP 状态码和响应体，
// 返回 0 表示这个接口用默认的成功应答。收到的请求按顺序记在 requests 里。
type fakeServer struct {
	handle   func(route string, r *http.Request, body string) (int, string)
	requests []string
}

func newFakeServer(t *testing.T) *fakeServer {
	f := &fakeServer{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		route := r.Method + " " + r.URL.Path
		f.requests = append(f.requests, route)
		status, body := 0, ""
		if f.handle != nil {
			status, body = f.handle(route, r, string(raw))
		}
		if status == 0 {
			status, body = http.StatusOK, defaultReplies[route]
		}
		if body == "" {
			t.Errorf("没有准备应答的请求: %s", route)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)

	old := []string{sklandAddr, skportAddr, hypergryphAddr, gryphlineAddr}
	sklandAddr, skportAddr, hypergryphAddr, gryphlineAddr = srv.URL, srv.URL, srv.URL, srv.URL
	t.Cleanup(func() { sklandAddr, skportAddr, hypergryphAddr, gryphlineAddr = old[0], old[1], old[2], old[3] })
	return f
}

// defaultReplies 是各接口成功时的应答
var defaultReplies = map[string]string{
	"POST /user/oauth2/v2/grant":                   `{"status":0,"data":{"code":"grant-code"}}`,
	"POST /web/v1/user/auth/generate_cred_by_code": `{"code":0,"data":{"cred":"new-cred","token":"new-token"}}`,
	"GET /user/info/v1/basic":                      `{"status":0,"data":{"hgId":"hg-1"}}`,
	"GET /api/v1/auth/refresh":                     `{"code":0,"data":{"token":"refreshed-token"}}`,
	"GET /api/v1/game/player/binding":              `{"code":0,"data":{"list":[{"appCode":"arknights","bindingList":[{"uid":"100","nickName":"博士","channelName":"官服"}]}]}}`,
	"POST /api/v1/game/attendance":                 `{"code":0,"data":{"awards":[{"count":2,"resource":{"name":"龙门币"}},{"count":1,"resource":{"name":"合成玉"}}]}}`,
}

func savedAccount() Account {
	var a Account
	a.Hypergryph.Token = "hg-token"
	a.Skland.Cred = "old-cred"
	a.Skland.Token = "old-token"
	return a
}

func TestLogin(t *testing.T) {
	server := newFakeServer(t)
	account, err := Login("hg-token", "国服")
	if err != nil {
		t.Fatal(err)
	}
	if account.UserId != "hg-1" || account.Skland.Cred != "new-cred" || account.Skland.Token != "new-token" || account.Hypergryph.Token != "hg-token" {
		t.Errorf("登录结果: %+v", account)
	}
	want := "POST /user/oauth2/v2/grant, POST /web/v1/user/auth/generate_cred_by_code, GET /user/info/v1/basic"
	if got := strings.Join(server.requests, ", "); got != want {
		t.Errorf("请求顺序: %s", got)
	}

	if _, err := Login("", "国服"); err == nil {
		t.Error("空 token 应当报错")
	}
}

func TestLoginRejectsBadToken(t *testing.T) {
	server := newFakeServer(t)
	server.handle = func(route string, _ *http.Request, _ string) (int, string) {
		if route == "POST /user/oauth2/v2/grant" {
			return http.StatusOK, `{"status":3,"type":"A","msg":"登录已过期"}`
		}
		return 0, ""
	}
	if _, err := Login("expired", "国服"); err == nil {
		t.Fatal("token 无效时应当报错")
	}
	if len(server.requests) != 1 {
		t.Errorf("授权失败后不应继续请求: %v", server.requests)
	}
}

func TestSignGamePlayer(t *testing.T) {
	server := newFakeServer(t)
	award, hasSigned, err := SignGamePlayer("100", savedAccount(), "国服")
	if err != nil || hasSigned {
		t.Fatalf("hasSigned = %v, err = %v", hasSigned, err)
	}
	if award != "龙门币*2, 合成玉*1" {
		t.Errorf("奖励: %q", award)
	}
	// 先刷新 token、确认 cred 有效，再签到
	want := "GET /api/v1/auth/refresh, GET /api/v1/game/player/binding, POST /api/v1/game/attendance"
	if got := strings.Join(server.requests, ", "); got != want {
		t.Errorf("请求顺序: %s", got)
	}
}

func TestSignGamePlayerAlreadySigned(t *testing.T) {
	server := newFakeServer(t)
	server.handle = func(route string, _ *http.Request, _ string) (int, string) {
		if route == "POST /api/v1/game/attendance" {
			return http.StatusForbidden, `{"code":10001,"message":"请勿重复签到！"}`
		}
		return 0, ""
	}
	award, hasSigned, err := SignGamePlayer("100", savedAccount(), "国服")
	if err != nil || !hasSigned || award != "" {
		t.Errorf("award = %q, hasSigned = %v, err = %v", award, hasSigned, err)
	}
}

func TestSignGamePlayerFails(t *testing.T) {
	server := newFakeServer(t)
	server.handle = func(route string, _ *http.Request, _ string) (int, string) {
		if route == "POST /api/v1/game/attendance" {
			return http.StatusForbidden, `{"code":10002,"message":"角色不存在"}`
		}
		return 0, ""
	}
	_, hasSigned, err := SignGamePlayer("100", savedAccount(), "国服")
	if err == nil || hasSigned {
		t.Errorf("签到失败应当返回错误: hasSigned = %v, err = %v", hasSigned, err)
	}
}

// cred 失效时用 token 重新登录，把新的凭据存进数据库，再用新凭据签到
func TestSignReloginWhenCredExpired(t *testing.T) {
	db := testkit.NewDB(t, nil)
	server := newFakeServer(t)
	var signCred string
	server.handle = func(route string, r *http.Request, _ string) (int, string) {
		switch route {
		case "GET /api/v1/game/player/binding":
			if r.Header.Get("cred") == "old-cred" {
				return http.StatusUnauthorized, `{"code":10002,"message":"用户未登录"}`
			}
		case "POST /api/v1/game/attendance":
			signCred = r.Header.Get("cred")
		}
		return 0, ""
	}
	if _, _, err := SignGamePlayer("100", savedAccount(), "国服"); err != nil {
		t.Fatal(err)
	}
	if signCred != "new-cred" {
		t.Errorf("签到用的 cred: %q", signCred)
	}
	if execs := db.Execs(); !strings.Contains(execs, "update user_account") || !strings.Contains(execs, "new-cred") || !strings.Contains(execs, "new-token") {
		t.Errorf("新凭据没有保存: %s", execs)
	}
}

// 森空岛会校验请求签名：md5(hex(hmac-sha256(token, 路径+参数+时间戳+签名头的JSON)))。
// 这里在服务器一侧按同样的规则算一遍，确认发出的请求签名正确。
func TestRequestIsSigned(t *testing.T) {
	server := newFakeServer(t)
	checked := false
	server.handle = func(route string, r *http.Request, body string) (int, string) {
		if route != "POST /api/v1/game/attendance" {
			return 0, ""
		}
		checked = true
		ts := r.Header.Get("timestamp")
		headers := fmt.Sprintf(`{"platform":%q,"timestamp":%q,"dId":%q,"vName":%q}`,
			r.Header.Get("platform"), ts, r.Header.Get("dId"), r.Header.Get("vName"))
		mac := hmac.New(sha256.New, []byte("refreshed-token"))
		mac.Write([]byte(r.URL.Path + body + ts + headers))
		sum := md5.Sum([]byte(hex.EncodeToString(mac.Sum(nil))))
		if want := hex.EncodeToString(sum[:]); r.Header.Get("sign") != want {
			t.Errorf("签名 = %s，应为 %s", r.Header.Get("sign"), want)
		}
		if !strings.Contains(body, `"uid":"100"`) || r.Header.Get("cred") != "old-cred" {
			t.Errorf("请求内容: cred = %s, body = %s", r.Header.Get("cred"), body)
		}
		return 0, ""
	}
	if _, _, err := SignGamePlayer("100", savedAccount(), "国服"); err != nil {
		t.Fatal(err)
	}
	if !checked {
		t.Error("没有发出签到请求")
	}
}

func TestArknightsPlayers(t *testing.T) {
	newFakeServer(t)
	players, err := ArknightsPlayers(savedAccount().Skland, "国服")
	if err != nil {
		t.Fatal(err)
	}
	if len(players) != 1 || players[0].Uid != "100" || players[0].NickName != "博士" {
		t.Errorf("角色列表: %+v", players)
	}
}
