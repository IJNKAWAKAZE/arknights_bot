// Package skland 封装森空岛（国服）、森空港（国际服）和鹰角官网的接口。
//
// 用法：先用 Login 登录拿到凭据并存起来，之后用凭据创建 Client，各个接口都是 Client 的方法：
//
//	client := skland.NewClient(credentials)
//	data, err := client.PlayerInfo(uid)
//
// 国服和国际服的差别（地址不同、有些接口国际服没有）都在这个包里处理，调用方不用关心。
package skland

import (
	"errors"
	"fmt"
	"log"
)

// Server 是账号所在的服务器，值就是数据库里 user_account.server_name 存的文字
type Server string

const (
	CN     Server = "国服"
	Global Server = "国际服"
)

// 国际服用不了某个功能的原因
const (
	// ReasonNoGlobalAPI 这个功能走的是鹰角国服官网，国际服没有对应的接口
	ReasonNoGlobalAPI = "国际服没有这个接口"
	// ReasonGlobalNotAdapted 森空港可能有对应的接口，但还没有接入和验证过
	ReasonGlobalNotAdapted = "国际服暂未适配"
)

// UnsupportedError 表示这个功能在国际服用不了
type UnsupportedError struct {
	Reason string
}

func (e *UnsupportedError) Error() string {
	return "国际服暂不支持此功能（" + e.Reason + "）"
}

// cnOnly 在国际服账号上返回 UnsupportedError，国服返回 nil
func (c *Client) cnOnly(reason string) error {
	if c.cred.Server == Global {
		return &UnsupportedError{Reason: reason}
	}
	return nil
}

// Credentials 是一个账号的登录凭据，对应数据库的 user_account
type Credentials struct {
	Server          Server
	UserID          string // 森空岛的用户 ID
	HypergryphToken string // 鹰角账号的 token，用户绑定时提供，凭据失效时用它重新登录
	Cred            string // 森空岛的 cred
	Token           string // 森空岛的 token，用来给请求签名
}

// Client 代表一个已登录的账号
type Client struct {
	cred Credentials

	// OnRelogin 在森空岛凭据失效、用鹰角 token 重新登录成功后调用，用来把新凭据存起来
	OnRelogin func(Credentials)

	ready bool // 本次使用中是否已经确认过凭据有效
}

// NewClient 用已有的凭据创建客户端
func NewClient(cred Credentials) *Client {
	return &Client{cred: cred}
}

// Login 用鹰角 token 登录森空岛，返回新的凭据
func Login(token string, server Server) (Credentials, error) {
	cred := Credentials{Server: server, HypergryphToken: token}
	if token == "" {
		return cred, errors.New("token is empty")
	}
	// 国服和国际服的森空岛在鹰角那边是两个不同的应用
	appCode := "4ca99fa6b56cc2ba"
	if server == Global {
		appCode = "6eb76d4e13aa36e6"
	}

	// 1. 用 token 换授权码
	granted, err := hgData(hgRequest(request{
		method: "POST",
		url:    server.hypergryph() + "/user/oauth2/v2/grant",
		body:   map[string]any{"type": 0, "token": token, "appCode": appCode},
	}))
	if err != nil {
		return cred, fmt.Errorf("grant app error: %w", err)
	}

	// 2. 用授权码换森空岛的 cred 和 token
	c := NewClient(cred)
	headers := map[string]string{}
	if server == CN {
		headers["did"] = deviceID
	}
	var login struct {
		Cred  string `json:"cred"`
		Token string `json:"token"`
	}
	err = c.sklandRequest(request{
		method:  "POST",
		url:     "/web/v1/user/auth/generate_cred_by_code",
		body:    map[string]any{"kind": 1, "code": granted.Get("code").String()},
		headers: headers,
	}, false, &login)
	if err != nil {
		return cred, fmt.Errorf("auth login by code error: %w", err)
	}

	// 3. 查出用户 ID
	userID, err := checkToken(token, server)
	if err != nil {
		return cred, fmt.Errorf("check token error: %w", err)
	}
	cred.UserID, cred.Cred, cred.Token = userID, login.Cred, login.Token
	return cred, nil
}

// checkToken 检查鹰角 token 是否有效，返回用户 ID
func checkToken(token string, server Server) (string, error) {
	data, err := hgData(hgRequest(request{
		method: "GET",
		url:    server.hypergryph() + "/user/info/v1/basic",
		query:  map[string]string{"token": token},
	}))
	if err != nil {
		return "", errors.New("token已失效请重新登录！")
	}
	return data.Get("hgId").String(), nil
}

// ensureLogin 确认凭据可用，每个 Client 只做一次。
// 森空岛的 token 会过期，所以每次都先刷新；cred 也失效时用鹰角 token 重新登录。
func (c *Client) ensureLogin() error {
	if c.ready {
		return nil
	}
	if err := c.refresh(); err != nil {
		log.Println("森空岛凭据失效，尝试重新登录:", err)
		if _, err := checkToken(c.cred.HypergryphToken, c.cred.Server); err != nil {
			return err
		}
		cred, err := Login(c.cred.HypergryphToken, c.cred.Server)
		if err != nil {
			return err
		}
		c.cred = cred
		if c.OnRelogin != nil {
			c.OnRelogin(cred)
		}
	}
	c.ready = true
	return nil
}

// refresh 刷新森空岛的 token，并请求一次角色列表确认 cred 还有效
func (c *Client) refresh() error {
	var refreshed struct {
		Token string `json:"token"`
	}
	err := c.sklandRequest(request{
		method:  "GET",
		url:     "/api/v1/auth/refresh",
		headers: map[string]string{"cred": c.cred.Cred},
	}, false, &refreshed)
	if err != nil {
		return fmt.Errorf("auth refresh error: %w", err)
	}
	c.cred.Token = refreshed.Token
	_, err = c.bindings()
	return err
}
