package skland

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeServer 是假的森空岛和鹰角服务器。每个真实的域名对应一个路径前缀（/skland、/skport、/hg ……），
// 这样能看出请求发到了哪里。handle 按"方法 路径"返回 HTTP 状态码和响应体，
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
			// 国际服的接口和国服一样，只是域名不同
			name := strings.NewReplacer("/skport/", "/skland/", "/gryphline/", "/hg/").Replace(route)
			status, body = http.StatusOK, defaultReplies[name]
		}
		if body == "" {
			t.Errorf("没有准备应答的请求: %s", route)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Set-Cookie", "ak-session=1")
		w.WriteHeader(status)
		io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)

	old := []string{sklandAddr, skportAddr, hypergryphAddr, gryphlineAddr, hypergryphAKAddr, bindingAddr}
	sklandAddr, skportAddr = srv.URL+"/skland", srv.URL+"/skport"
	hypergryphAddr, gryphlineAddr = srv.URL+"/hg", srv.URL+"/gryphline"
	hypergryphAKAddr, bindingAddr = srv.URL+"/ak", srv.URL+"/binding"
	t.Cleanup(func() {
		sklandAddr, skportAddr, hypergryphAddr, gryphlineAddr, hypergryphAKAddr, bindingAddr = old[0], old[1], old[2], old[3], old[4], old[5]
	})
	return f
}

// defaultReplies 是各接口成功时的应答
var defaultReplies = map[string]string{
	"POST /hg/user/oauth2/v2/grant":                       `{"status":0,"data":{"code":"grant-code","token":"grant-token"}}`,
	"POST /skland/web/v1/user/auth/generate_cred_by_code": `{"code":0,"data":{"cred":"new-cred","token":"new-token"}}`,
	"GET /hg/user/info/v1/basic":                          `{"status":0,"data":{"hgId":"hg-1"}}`,
	"GET /skland/api/v1/auth/refresh":                     `{"code":0,"data":{"token":"refreshed-token"}}`,
	"GET /skland/api/v1/game/player/binding":              `{"code":0,"data":{"list":[{"appCode":"arknights","bindingList":[{"uid":"100","nickName":"博士","channelName":"官服"}]}]}}`,
	"POST /skland/api/v1/game/attendance":                 `{"code":0,"data":{"awards":[{"count":2,"resource":{"name":"龙门币"}},{"count":1,"resource":{"name":"合成玉"}}]}}`,
	"GET /skland/api/v1/game/player/info":                 `{"code":0,"data":{"status":{"name":"博士#1234","ap":{"current":120,"max":135}}}}`,
	"GET /skland/api/v1/game/player/statistic":            `{"code":0,"data":{"rank":{"score":0}}}`,
	"GET /skland/api/v1/game/cultivate/player":            `{"code":0,"data":{"items":[{"id":"4001","count":"5000"}]}}`,
	"GET /skland/api/v1/game/cards":                       `{"code":0,"data":{"list":[{}]}}`,
	"POST /binding/account/binding/v1/u8_token_by_uid":    `{"status":0,"data":{"token":"u8-token"}}`,
	"POST /ak/user/api/role/login":                        `{"code":0}`,
	"GET /ak/user/api/inquiry/gacha/cate":                 `{"code":0,"data":[{"id":"normal","name":"常规寻访"}]}`,
	"POST /ak/user/api/gift/exchange":                     `{"code":0,"msg":""}`,
	"POST /hg/general/v1/gen_scan/login":                  `{"status":0,"data":{"scanId":"scan-1","scanUrl":"hypergryph://scan?id=scan-1"}}`,
	"GET /hg/general/v1/scan_status":                      `{"status":101,"msg":"已扫码待确认"}`,
	"POST /hg/user/auth/v1/token_by_scan_code":            `{"status":0,"data":{"token":"scanned-token"}}`,
}

func savedClient(server Server) *Client {
	return NewClient(Credentials{Server: server, UserID: "hg-1", HypergryphToken: "hg-token", Cred: "old-cred", Token: "old-token"})
}

func wantRequests(t *testing.T, server *fakeServer, want ...string) {
	t.Helper()
	if got := strings.Join(server.requests, ", "); got != strings.Join(want, ", ") {
		t.Errorf("请求顺序: %s\n应为: %s", got, strings.Join(want, ", "))
	}
}

func TestLogin(t *testing.T) {
	server := newFakeServer(t)
	cred, err := Login("hg-token", CN)
	if err != nil {
		t.Fatal(err)
	}
	want := Credentials{Server: CN, UserID: "hg-1", HypergryphToken: "hg-token", Cred: "new-cred", Token: "new-token"}
	if cred != want {
		t.Errorf("登录结果: %+v", cred)
	}
	wantRequests(t, server, "POST /hg/user/oauth2/v2/grant", "POST /skland/web/v1/user/auth/generate_cred_by_code", "GET /hg/user/info/v1/basic")

	if _, err := Login("", CN); err == nil {
		t.Error("空 token 应当报错")
	}
}

// 国际服走森空港和 gryphline 的域名，应用编号也不同
func TestLoginGlobal(t *testing.T) {
	server := newFakeServer(t)
	var appCode string
	server.handle = func(route string, _ *http.Request, body string) (int, string) {
		if route == "POST /gryphline/user/oauth2/v2/grant" {
			appCode = body
		}
		return 0, ""
	}
	cred, err := Login("hg-token", Global)
	if err != nil {
		t.Fatal(err)
	}
	if cred.Server != Global || cred.Cred != "new-cred" {
		t.Errorf("登录结果: %+v", cred)
	}
	if !strings.Contains(appCode, "6eb76d4e13aa36e6") {
		t.Errorf("授权请求: %s", appCode)
	}
	wantRequests(t, server, "POST /gryphline/user/oauth2/v2/grant", "POST /skport/web/v1/user/auth/generate_cred_by_code", "GET /gryphline/user/info/v1/basic")
}

func TestLoginRejectsBadToken(t *testing.T) {
	server := newFakeServer(t)
	server.handle = func(route string, _ *http.Request, _ string) (int, string) {
		if route == "POST /hg/user/oauth2/v2/grant" {
			return http.StatusOK, `{"status":3,"type":"A","msg":"登录已过期"}`
		}
		return 0, ""
	}
	if _, err := Login("expired", CN); err == nil || !strings.Contains(err.Error(), "登录已过期") {
		t.Errorf("err = %v", err)
	}
	wantRequests(t, server, "POST /hg/user/oauth2/v2/grant")
}

func TestSign(t *testing.T) {
	server := newFakeServer(t)
	award, alreadySigned, err := savedClient(CN).Sign("100")
	if err != nil || alreadySigned {
		t.Fatalf("alreadySigned = %v, err = %v", alreadySigned, err)
	}
	if award != "龙门币*2, 合成玉*1" {
		t.Errorf("奖励: %q", award)
	}
	// 先刷新 token、确认 cred 有效，再签到
	wantRequests(t, server, "GET /skland/api/v1/auth/refresh", "GET /skland/api/v1/game/player/binding", "POST /skland/api/v1/game/attendance")
}

func TestSignGlobal(t *testing.T) {
	server := newFakeServer(t)
	var language string
	server.handle = func(route string, r *http.Request, _ string) (int, string) {
		if route == "POST /skport/api/v1/game/attendance" {
			language = r.Header.Get("sk-language")
		}
		return 0, ""
	}
	if _, _, err := savedClient(Global).Sign("100"); err != nil {
		t.Fatal(err)
	}
	if language != "zh_Hans" {
		t.Errorf("sk-language = %q", language)
	}
	wantRequests(t, server, "GET /skport/api/v1/auth/refresh", "GET /skport/api/v1/game/player/binding", "POST /skport/api/v1/game/attendance")
}

func TestSignAlreadySigned(t *testing.T) {
	server := newFakeServer(t)
	server.handle = func(route string, _ *http.Request, _ string) (int, string) {
		if route == "POST /skland/api/v1/game/attendance" {
			return http.StatusForbidden, `{"code":10001,"message":"请勿重复签到！"}`
		}
		return 0, ""
	}
	award, alreadySigned, err := savedClient(CN).Sign("100")
	if err != nil || !alreadySigned || award != "" {
		t.Errorf("award = %q, alreadySigned = %v, err = %v", award, alreadySigned, err)
	}
}

func TestSignFails(t *testing.T) {
	server := newFakeServer(t)
	server.handle = func(route string, _ *http.Request, _ string) (int, string) {
		if route == "POST /skland/api/v1/game/attendance" {
			return http.StatusForbidden, `{"code":10002,"message":"角色不存在"}`
		}
		return 0, ""
	}
	_, alreadySigned, err := savedClient(CN).Sign("100")
	if err == nil || alreadySigned {
		t.Fatalf("签到失败应当返回错误: alreadySigned = %v, err = %v", alreadySigned, err)
	}
	// 接口给出的错误码和原因都能取到
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != 10002 || apiErr.Message != "角色不存在" {
		t.Errorf("err = %v", err)
	}
}

// cred 失效时用 token 重新登录，把新凭据交给 OnRelogin，再用新凭据签到
func TestReloginWhenCredExpired(t *testing.T) {
	for _, failing := range []string{"GET /skland/api/v1/auth/refresh", "GET /skland/api/v1/game/player/binding"} {
		t.Run(failing, func(t *testing.T) {
			server := newFakeServer(t)
			var signCred string
			server.handle = func(route string, r *http.Request, _ string) (int, string) {
				if route == failing && r.Header.Get("cred") == "old-cred" {
					return http.StatusUnauthorized, `{"code":10002,"message":"用户未登录"}`
				}
				if route == "POST /skland/api/v1/game/attendance" {
					signCred = r.Header.Get("cred")
				}
				return 0, ""
			}
			client := savedClient(CN)
			var saved []Credentials
			client.OnRelogin = func(cred Credentials) { saved = append(saved, cred) }
			if _, _, err := client.Sign("100"); err != nil {
				t.Fatal(err)
			}
			if signCred != "new-cred" {
				t.Errorf("签到用的 cred: %q", signCred)
			}
			want := Credentials{Server: CN, UserID: "hg-1", HypergryphToken: "hg-token", Cred: "new-cred", Token: "new-token"}
			if len(saved) != 1 || saved[0] != want {
				t.Errorf("交给 OnRelogin 的凭据: %+v", saved)
			}
		})
	}
}

// 鹰角 token 也失效时没法重新登录，要让用户重新绑定
func TestReloginFailsWhenTokenExpired(t *testing.T) {
	server := newFakeServer(t)
	server.handle = func(route string, _ *http.Request, _ string) (int, string) {
		switch route {
		case "GET /skland/api/v1/auth/refresh":
			return http.StatusUnauthorized, `{"code":10002,"message":"用户未登录"}`
		case "GET /hg/user/info/v1/basic":
			return http.StatusOK, `{"status":3,"msg":"登录已过期"}`
		}
		return 0, ""
	}
	client := savedClient(CN)
	client.OnRelogin = func(Credentials) { t.Error("没有登录成功，不应该保存凭据") }
	if _, err := client.PlayerInfo("100"); err == nil || !strings.Contains(err.Error(), "token已失效") {
		t.Errorf("err = %v", err)
	}
}

// 同一个 Client 连续请求几个接口，只在第一次检查凭据
func TestLoginIsCheckedOncePerClient(t *testing.T) {
	server := newFakeServer(t)
	client := savedClient(CN)
	if _, err := client.PlayerInfo("100"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Cultivate("100"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Cards(); err != nil {
		t.Fatal(err)
	}
	wantRequests(t, server,
		"GET /skland/api/v1/auth/refresh", "GET /skland/api/v1/game/player/binding",
		"GET /skland/api/v1/game/player/info", "GET /skland/api/v1/game/cultivate/player", "GET /skland/api/v1/game/cards")
}

// 森空岛会校验请求签名：md5(hex(hmac-sha256(token, 路径+参数+时间戳+签名头的JSON)))。
// 这里在服务器一侧按同样的规则算一遍，确认发出的请求签名正确。
func TestRequestIsSigned(t *testing.T) {
	server := newFakeServer(t)
	checked := 0
	server.handle = func(route string, r *http.Request, body string) (int, string) {
		if route != "POST /skland/api/v1/game/attendance" && route != "GET /skland/api/v1/game/player/info" {
			return 0, ""
		}
		checked++
		params := body // POST 签的是请求体，GET 签的是网址参数
		if r.Method == "GET" {
			params = r.URL.RawQuery
		}
		ts := r.Header.Get("timestamp")
		headers := fmt.Sprintf(`{"platform":%q,"timestamp":%q,"dId":%q,"vName":%q}`,
			r.Header.Get("platform"), ts, r.Header.Get("dId"), r.Header.Get("vName"))
		mac := hmac.New(sha256.New, []byte("refreshed-token"))
		mac.Write([]byte(strings.TrimPrefix(r.URL.Path, "/skland") + params + ts + headers))
		sum := md5.Sum([]byte(hex.EncodeToString(mac.Sum(nil))))
		if want := hex.EncodeToString(sum[:]); r.Header.Get("sign") != want {
			t.Errorf("%s 的签名 = %s，应为 %s", route, r.Header.Get("sign"), want)
		}
		if r.Header.Get("cred") != "old-cred" || !strings.Contains(body+r.URL.RawQuery, "100") {
			t.Errorf("请求内容: cred = %s, body = %s, query = %s", r.Header.Get("cred"), body, r.URL.RawQuery)
		}
		return 0, ""
	}
	client := savedClient(CN)
	if _, _, err := client.Sign("100"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.PlayerInfo("100"); err != nil {
		t.Fatal(err)
	}
	if checked != 2 {
		t.Errorf("检查了 %d 个请求的签名，应为 2", checked)
	}
}

func TestPlayers(t *testing.T) {
	newFakeServer(t)
	players, err := savedClient(CN).Players()
	if err != nil {
		t.Fatal(err)
	}
	if len(players) != 1 || players[0].Uid != "100" || players[0].NickName != "博士" {
		t.Errorf("角色列表: %+v", players)
	}
}

func TestPlayerData(t *testing.T) {
	server := newFakeServer(t)
	var query string
	server.handle = func(route string, r *http.Request, _ string) (int, string) {
		if route == "GET /skland/api/v1/game/player/info" {
			query = r.URL.RawQuery
		}
		return 0, ""
	}
	client := savedClient(CN)
	info, err := client.PlayerInfo("100")
	if err != nil {
		t.Fatal(err)
	}
	if info.Status.Name != "博士#1234" || info.Status.Ap.Current != 120 || query != "uid=100" {
		t.Errorf("角色信息: %+v, 请求参数: %s", info.Status, query)
	}
	cultivate, err := client.Cultivate("100")
	if err != nil || len(cultivate.Items) != 1 {
		t.Errorf("养成数据: %+v, err = %v", cultivate, err)
	}
	if _, err := client.Statistic("100"); err != nil {
		t.Error(err)
	}
	cards, err := client.Cards()
	if err != nil || len(cards.List) != 1 {
		t.Errorf("名片: %+v, err = %v", cards, err)
	}
}

// 接口报错或者没给数据时要返回错误，不能把空数据当成结果
func TestPlayerDataErrors(t *testing.T) {
	for name, reply := range map[string]string{
		"接口报错":   `{"code":10000,"message":"请求异常"}`,
		"没有数据":   `{"code":0,"message":"OK","data":null}`,
		"不是JSON": `<html>502</html>`,
	} {
		t.Run(name, func(t *testing.T) {
			server := newFakeServer(t)
			server.handle = func(route string, _ *http.Request, _ string) (int, string) {
				if route == "GET /skland/api/v1/game/player/info" {
					return http.StatusOK, reply
				}
				return 0, ""
			}
			if _, err := savedClient(CN).PlayerInfo("100"); err == nil {
				t.Error("应当返回错误")
			}
		})
	}
}

// 国际服用不了的功能直接返回 UnsupportedError，不发任何请求
func TestGlobalUnsupported(t *testing.T) {
	server := newFakeServer(t)
	client := savedClient(Global)
	calls := map[string]func() error{
		"Statistic": func() error { _, err := client.Statistic("100"); return err },
		"Cultivate": func() error { _, err := client.Cultivate("100"); return err },
		"Cards":     func() error { _, err := client.Cards(); return err },
		"Gacha":     func() error { _, err := client.Gacha("100"); return err },
		"Redeem":    func() error { _, err := client.Redeem("100", "CDK"); return err },
	}
	for name, call := range calls {
		var unsupported *UnsupportedError
		if err := call(); !errors.As(err, &unsupported) || unsupported.Reason == "" {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	wantRequests(t, server)

	// 国际服能用的：角色信息
	if _, err := client.PlayerInfo("100"); err != nil {
		t.Error(err)
	}
}

func TestGacha(t *testing.T) {
	server := newFakeServer(t)
	var pages []string
	server.handle = func(route string, r *http.Request, _ string) (int, string) {
		if strings.HasPrefix(route, "GET /ak/") || route == "POST /ak/user/api/gift/exchange" {
			if r.Header.Get("X-Account-Token") != "hg-token" || r.Header.Get("X-Role-Token") != "u8-token" || r.Header.Get("Cookie") != "ak-session=1" {
				t.Errorf("%s 的登录信息不对: %v", route, r.Header)
			}
		}
		if route != "GET /ak/user/api/inquiry/gacha/history" {
			return 0, ""
		}
		q := r.URL.Query()
		pages = append(pages, q.Get("category")+"@"+q.Get("gachaTs")+"/"+q.Get("pos"))
		if q.Get("gachaTs") == "0" {
			return http.StatusOK, `{"code":0,"data":{"hasMore":true,"list":[
				{"poolName":"常驻","charName":"能天使","rarity":5,"isNew":true,"gachaTs":"1700000002","pos":1},
				{"poolName":"常驻","charName":"芬","rarity":2,"gachaTs":"1700000002","pos":0}]}}`
		}
		return http.StatusOK, `{"code":0,"data":{"hasMore":false,"list":[{"poolName":"常驻","charName":"克洛丝","rarity":2,"gachaTs":"1700000001","pos":9}]}}`
	}
	chars, err := savedClient(CN).Gacha("100")
	if err != nil {
		t.Fatal(err)
	}
	if len(chars) != 3 || chars[0] != (Char{PoolName: "常驻", PoolOrder: 1, Name: "能天使", IsNew: true, Rarity: 5, Ts: 1700000002}) || chars[2].Name != "克洛丝" {
		t.Errorf("抽卡记录: %+v", chars)
	}
	// 第二页从第一页最后一条记录的位置接着取
	if got := strings.Join(pages, ", "); got != "normal@0/0, normal@1700000002/0" {
		t.Errorf("翻页: %s", got)
	}
	wantRequests(t, server,
		"GET /hg/user/info/v1/basic", "POST /hg/user/oauth2/v2/grant", "POST /binding/account/binding/v1/u8_token_by_uid", "POST /ak/user/api/role/login",
		"GET /ak/user/api/inquiry/gacha/cate", "GET /ak/user/api/inquiry/gacha/history", "GET /ak/user/api/inquiry/gacha/history")
}

func TestRedeem(t *testing.T) {
	server := newFakeServer(t)
	reply := ""
	var sent string
	server.handle = func(route string, _ *http.Request, body string) (int, string) {
		if route == "POST /ak/user/api/gift/exchange" {
			sent = body
			if reply != "" {
				return http.StatusOK, reply
			}
		}
		return 0, ""
	}
	failure, err := savedClient(CN).Redeem("100", "ABC123")
	if err != nil || failure != "" {
		t.Errorf("兑换成功: failure = %q, err = %v", failure, err)
	}
	if sent != `{"giftCode":"ABC123"}` {
		t.Errorf("兑换请求: %s", sent)
	}

	reply = `{"code":1001,"msg":"兑换码不存在"}`
	failure, err = savedClient(CN).Redeem("100", "ABC123")
	if err != nil || failure != "兑换码不存在" {
		t.Errorf("兑换失败: failure = %q, err = %v", failure, err)
	}
}

func TestRedeemNeedsValidToken(t *testing.T) {
	server := newFakeServer(t)
	server.handle = func(route string, _ *http.Request, _ string) (int, string) {
		if route == "GET /hg/user/info/v1/basic" {
			return http.StatusOK, `{"status":3,"msg":"登录已过期"}`
		}
		return 0, ""
	}
	if _, err := savedClient(CN).Redeem("100", "ABC123"); err == nil || !strings.Contains(err.Error(), "token已失效") {
		t.Errorf("err = %v", err)
	}
	wantRequests(t, server, "GET /hg/user/info/v1/basic")
}

func TestScanLogin(t *testing.T) {
	server := newFakeServer(t)
	login, err := GenScanLogin()
	if err != nil || login.ScanId != "scan-1" || login.ScanUrl == "" {
		t.Fatalf("二维码: %+v, err = %v", login, err)
	}
	// 状态码不为 0 表示扫码进度，不是出错
	status, code, err := GetScanStatus("scan-1")
	if err != nil || status != ScanStatusScanned || code != "" {
		t.Errorf("status = %d, code = %q, err = %v", status, code, err)
	}
	server.handle = func(route string, r *http.Request, _ string) (int, string) {
		if route == "GET /hg/general/v1/scan_status" && r.URL.Query().Get("scanId") == "scan-1" {
			return http.StatusOK, `{"status":0,"data":{"scanCode":"code-1"}}`
		}
		return 0, ""
	}
	status, code, err = GetScanStatus("scan-1")
	if err != nil || status != ScanStatusConfirmed || code != "code-1" {
		t.Errorf("status = %d, code = %q, err = %v", status, code, err)
	}
	token, err := TokenByScanCode(code)
	if err != nil || token != "scanned-token" {
		t.Errorf("token = %q, err = %v", token, err)
	}
	if _, err := TokenByScanCode(""); err == nil {
		t.Error("空 scanCode 应当报错")
	}
}
