package skland

import (
	"errors"
	"fmt"
	"log"
	"strconv"
)

// 这个文件里是鹰角国服官网（ak.hypergryph.com）的功能：抽卡记录和兑换码。国际服没有对应的接口。

// officialSession 是登录官网后得到的凭据，官网的接口都要带上
type officialSession struct {
	token   string // 鹰角 token
	u8Token string
	cookie  string
}

func (s officialSession) headers() map[string]string {
	return map[string]string{
		"X-Account-Token": s.token,
		"X-Role-Token":    s.u8Token,
		"Cookie":          s.cookie,
	}
}

// loginOfficial 用鹰角 token 登录官网
func (c *Client) loginOfficial(uid string) (officialSession, error) {
	session := officialSession{token: c.cred.HypergryphToken}
	if session.token == "" {
		return session, errors.New("token is empty")
	}
	// 1. 换官网的授权 token
	granted, _, err := hgRequest(request{
		method: "POST",
		url:    hypergryphAddr + "/user/oauth2/v2/grant",
		body:   map[string]any{"type": 1, "token": session.token, "appCode": "be36d44aa36bfb5b"},
	})
	if err != nil {
		return session, fmt.Errorf("grant app error: %w", err)
	}
	// 2. 换这个角色的 u8 token
	u8, _, err := hgRequest(request{
		method: "POST",
		url:    bindingAddr + "/account/binding/v1/u8_token_by_uid",
		body:   map[string]any{"token": granted.Get("data.token").String(), "uid": uid},
	})
	if err != nil {
		return session, fmt.Errorf("get u8token error: %w", err)
	}
	session.u8Token = u8.Get("data.token").String()
	// 3. 登录，拿到 cookie
	login, header, err := hgRequest(request{
		method: "POST",
		url:    hypergryphAKAddr + "/user/api/role/login",
		body:   map[string]any{"share_by": "", "share_type": "", "source_from": "", "token": session.u8Token},
	})
	if err != nil || login.Raw == "" {
		return session, fmt.Errorf("登录失败：%w", err)
	}
	session.cookie = header.Get("Set-Cookie")
	return session, nil
}

// officialLogin 检查能不能用官网的功能，可以的话登录官网
func (c *Client) officialLogin(uid string) (officialSession, error) {
	if err := c.cnOnly(ReasonNoGlobalAPI); err != nil {
		return officialSession{}, err
	}
	if _, err := checkToken(c.cred.HypergryphToken, CN); err != nil {
		return officialSession{}, err
	}
	session, err := c.loginOfficial(uid)
	if err != nil {
		log.Println(err)
		return session, errors.New("登录失败")
	}
	return session, nil
}

// Gacha 获取角色的全部抽卡记录。仅国服。
func (c *Client) Gacha(uid string) ([]Char, error) {
	session, err := c.officialLogin(uid)
	if err != nil {
		return nil, err
	}
	// 先取卡池分类，再一类一类翻页取记录
	pools, _, err := hgRequest(request{
		method:  "GET",
		url:     hypergryphAKAddr + "/user/api/inquiry/gacha/cate",
		query:   map[string]string{"uid": uid},
		headers: session.headers(),
	})
	if err != nil {
		return nil, err
	}
	var chars []Char
	for _, pool := range pools.Get("data").Array() {
		lastTs, lastPos := "0", "0"
		for {
			page, _, err := hgRequest(request{
				method: "GET",
				url:    hypergryphAKAddr + "/user/api/inquiry/gacha/history",
				query: map[string]string{
					"uid": uid, "category": pool.Get("id").String(), "size": "199", "gachaTs": lastTs, "pos": lastPos,
				},
				headers: session.headers(),
			})
			if err != nil {
				return chars, err
			}
			for _, record := range page.Get("data.list").Array() {
				ts, pos := record.Get("gachaTs").Int(), int(record.Get("pos").Int())
				chars = append(chars, Char{
					PoolName:  record.Get("poolName").String(),
					PoolOrder: pos,
					Name:      record.Get("charName").String(),
					IsNew:     record.Get("isNew").Bool(),
					Rarity:    record.Get("rarity").Int(),
					Ts:        ts,
				})
				lastTs, lastPos = strconv.FormatInt(ts, 10), strconv.Itoa(pos)
			}
			if !page.Get("data.hasMore").Bool() {
				break
			}
		}
	}
	return chars, nil
}

// Redeem 给角色兑换 CDK。仅国服。
// 兑换成功时 failure 为空；官网拒绝兑换时 failure 是官网给出的原因（比如"兑换码不存在"）。
func (c *Client) Redeem(uid, cdk string) (failure string, err error) {
	session, err := c.officialLogin(uid)
	if err != nil {
		return "", err
	}
	headers := session.headers()
	headers["Accept"] = "application/json"
	result, _, err := hgRequest(request{
		method:  "POST",
		url:     hypergryphAKAddr + "/user/api/gift/exchange",
		body:    map[string]any{"giftCode": cdk},
		headers: headers,
	})
	if err != nil {
		return "", fmt.Errorf("发送兑换请求失败: %w", err)
	}
	if code := result.Get("code").String(); code != "" && code != "0" {
		return result.Get("msg").String(), nil
	}
	return "", nil
}
