package skland

import (
	"bytes"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"arknights_bot/config"

	"github.com/tidwall/gjson"
)

// 各个接口的地址。声明成变量是为了测试时能指向本地的假服务器。
var (
	sklandAddr       = "https://zonai.skland.com" // 森空岛（国服）
	skportAddr       = "https://zonai.skport.com" // 森空港（国际服）
	hypergryphAddr   = "https://as.hypergryph.com"
	gryphlineAddr    = "https://as.gryphline.com" // 国际服的鹰角账号
	hypergryphAKAddr = "https://ak.hypergryph.com"
	bindingAddr      = "https://binding-api-account-prod.hypergryph.com"
)

func (s Server) skland() string {
	if s == Global {
		return skportAddr
	}
	return sklandAddr
}

func (s Server) hypergryph() string {
	if s == Global {
		return gryphlineAddr
	}
	return hypergryphAddr
}

const (
	sklandUserAgent = "Skland/1.21.0 (com.hypergryph.skland; build:102100065; iOS 17.6.0; ) Alamofire/5.7.1"
	// deviceID 是森空岛要求的设备标识
	deviceID = "Bj66AcV2oNTRLsjETDYHFlkU+z3hmjyq4HYuyvrda9FQlVFYSzw5N7HuNvjgZ2TjfA7MUSCNQwGmllbarpuAHrQ=="

	requestTimeout = 30 * time.Second
)

// request 描述一次请求
type request struct {
	method  string
	url     string            // 鹰角的接口写完整地址；森空岛的接口只写路径
	query   map[string]string // 网址里的参数
	body    any               // 请求体，会编码成 JSON；nil 表示没有
	headers map[string]string
}

// APIError 是接口明确返回的错误
type APIError struct {
	Code    int64
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("code: %d, message: %s", e.Code, e.Message)
}

// send 发出请求，返回状态码、响应头和响应体
func send(client *http.Client, r request, bodyJSON []byte) (int, http.Header, []byte, error) {
	var body io.Reader
	if bodyJSON != nil {
		body = bytes.NewReader(bodyJSON)
	}
	req, err := http.NewRequest(r.method, r.url, body)
	if err != nil {
		return 0, nil, nil, err
	}
	req.URL.RawQuery = encodeQuery(r.query)
	for key, value := range r.headers {
		req.Header.Set(key, value)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, data, err
}

func encodeQuery(query map[string]string) string {
	values := url.Values{}
	for key, value := range query {
		values.Set(key, value)
	}
	return values.Encode()
}

func encodeBody(body any) ([]byte, error) {
	if body == nil {
		return nil, nil
	}
	return json.Marshal(body)
}

// ---- 鹰角的接口 ----

var hgClient = &http.Client{Timeout: requestTimeout}

// hgRequest 请求鹰角的接口，返回解析好的 JSON 和响应头。
// 这些接口的返回格式不统一，是否成功由调用方判断（多数可以用 hgData）。
func hgRequest(r request) (gjson.Result, http.Header, error) {
	bodyJSON, err := encodeBody(r.body)
	if err != nil {
		return gjson.Result{}, nil, err
	}
	headers := map[string]string{}
	if userAgent := config.Get().API.UserAgent; userAgent != "" {
		headers["User-Agent"] = userAgent
	}
	if bodyJSON != nil {
		headers["Content-Type"] = "application/json"
	}
	for key, value := range r.headers {
		headers[key] = value
	}
	r.headers = headers
	_, header, data, err := send(hgClient, r, bodyJSON)
	if err != nil {
		return gjson.Result{}, nil, fmt.Errorf("[hypergryph] %w", err)
	}
	return gjson.ParseBytes(data), header, nil
}

// hgData 用于返回 {"status":0,"msg":"...","data":{...}} 的鹰角接口：status 不为 0 时返回错误，否则返回 data
func hgData(result gjson.Result, _ http.Header, err error) (gjson.Result, error) {
	if err != nil {
		return gjson.Result{}, err
	}
	status := result.Get("status")
	if !status.Exists() || status.Int() != 0 {
		return gjson.Result{}, fmt.Errorf("[hypergryph] status: %s, msg: %s", status.Raw, result.Get("msg").String())
	}
	return result.Get("data"), nil
}

// ---- 森空岛的接口 ----

// 森空岛的请求可以走代理（配置里的 proxy），每次请求时读配置，改了配置不用重启
var sklandClient = &http.Client{
	Timeout: requestTimeout,
	Transport: &http.Transport{
		Proxy: func(*http.Request) (*url.URL, error) {
			proxy := config.Get().Proxy
			if proxy == "" {
				return nil, nil
			}
			return url.Parse(proxy)
		},
	},
}

// sklandRequest 请求森空岛（国际服是森空港）的接口，把返回的 data 解析到 out 里（out 为 nil 时不解析）。
// signed 为 true 时带上凭据和签名，除了登录和刷新，其他接口都需要。
// 接口返回的 code 不为 0 时返回 *APIError。
func (c *Client) sklandRequest(r request, signed bool, out any) error {
	name := "skland"
	if c.cred.Server == Global {
		name = "skport"
	}
	bodyJSON, err := encodeBody(r.body)
	if err != nil {
		return err
	}
	headers := map[string]string{
		"User-Agent":   sklandUserAgent,
		"Accept":       "application/json",
		"Content-Type": "application/json",
		"Connection":   "close",
	}
	for key, value := range r.headers {
		headers[key] = value
	}
	if signed {
		for key, value := range c.signHeaders(r, bodyJSON) {
			headers[key] = value
		}
	}
	path := r.url
	r.url, r.headers = c.cred.Server.skland()+path, headers

	status, _, raw, err := send(sklandClient, r, bodyJSON)
	if err != nil {
		return fmt.Errorf("[%s] %w", name, err)
	}
	switch status {
	case http.StatusMethodNotAllowed:
		log.Println(string(raw))
		return errors.New("服务器被墙了！")
	case http.StatusUnauthorized:
		log.Println(string(raw))
		return errors.New("cred无效！")
	}
	result := gjson.ParseBytes(raw)
	code := result.Get("code")
	if !code.Exists() {
		return fmt.Errorf("[%s] 状态码 %d，返回内容无法识别", name, status)
	}
	if code.Int() != 0 {
		return &APIError{Code: code.Int(), Message: result.Get("message").String()}
	}
	if out == nil {
		return nil
	}
	data := result.Get("data")
	if !data.Exists() || data.Type == gjson.Null {
		return fmt.Errorf("[%s] 接口没有返回数据", name)
	}
	if err := json.Unmarshal([]byte(data.Raw), out); err != nil {
		return fmt.Errorf("[%s] 解析返回数据失败: %w", name, err)
	}
	return nil
}

// signHeaders 生成带签名的请求头。
// 签名 = md5(hex(hmac-sha256(森空岛token, 路径 + 参数 + 时间戳 + 下面四个头的JSON)))，
// 其中"参数"在 GET 请求里是网址参数，其他请求里是请求体。
func (c *Client) signHeaders(r request, bodyJSON []byte) map[string]string {
	timestamp := strconv.FormatInt(time.Now().Unix()-7, 10)
	// 字段顺序是签名的一部分，不能调换
	info, _ := json.Marshal(struct {
		Platform  string `json:"platform"`
		Timestamp string `json:"timestamp"`
		DId       string `json:"dId"`
		VName     string `json:"vName"`
	}{"3", timestamp, deviceID, "1.0.0"})

	params := encodeQuery(r.query)
	if r.method != "GET" {
		params = string(bodyJSON)
		if bodyJSON == nil {
			params = "null"
		}
	}
	mac := hmac.New(sha256.New, []byte(c.cred.Token))
	mac.Write([]byte(r.url + params + timestamp + string(info)))
	sum := md5.Sum([]byte(hex.EncodeToString(mac.Sum(nil))))

	return map[string]string{
		"platform":  "3",
		"timestamp": timestamp,
		"dId":       deviceID,
		"vName":     "1.0.0",
		"cred":      c.cred.Cred,
		"sign":      hex.EncodeToString(sum[:]),
	}
}
