package skland

// bindings 请求这个账号绑定的全部游戏角色
func (c *Client) bindings() ([]*PlayersByApp, error) {
	var data ListPlayerData
	err := c.sklandRequest(request{method: "GET", url: "/api/v1/game/player/binding"}, true, &data)
	return data.List, err
}

// Players 返回这个账号绑定的明日方舟角色。
// 只在刚登录（Login）拿到凭据后使用，所以不再检查凭据是否过期。
func (c *Client) Players() ([]*Player, error) {
	apps, err := c.bindings()
	if err != nil {
		return nil, err
	}
	for _, app := range apps {
		if app.AppCode == "arknights" {
			return app.BindingList, nil
		}
	}
	return nil, nil
}

// playerData 请求一个带 uid 参数的角色数据接口
func (c *Client) playerData(path, uid string, out any) error {
	if err := c.ensureLogin(); err != nil {
		return err
	}
	return c.sklandRequest(request{method: "GET", url: path, query: map[string]string{"uid": uid}}, true, out)
}

// PlayerInfo 获取角色信息（干员、基建、理智等）
func (c *Client) PlayerInfo(uid string) (*PlayerData, error) {
	data := &PlayerData{}
	return data, c.playerData("/api/v1/game/player/info", uid, data)
}

// Statistic 获取角色概况。仅国服。
func (c *Client) Statistic(uid string) (*PlayerStatistic, error) {
	if err := c.cnOnly(ReasonGlobalNotAdapted); err != nil {
		return nil, err
	}
	data := &PlayerStatistic{}
	return data, c.playerData("/api/v1/game/player/statistic", uid, data)
}

// Cultivate 获取养成数据（技能、模组、仓库）。仅国服。
func (c *Client) Cultivate(uid string) (*PlayerCultivate, error) {
	if err := c.cnOnly(ReasonGlobalNotAdapted); err != nil {
		return nil, err
	}
	data := &PlayerCultivate{}
	return data, c.playerData("/api/v1/game/cultivate/player", uid, data)
}

// Cards 获取名片。仅国服。
func (c *Client) Cards() (*PlayerCards, error) {
	if err := c.cnOnly(ReasonGlobalNotAdapted); err != nil {
		return nil, err
	}
	if err := c.ensureLogin(); err != nil {
		return nil, err
	}
	data := &PlayerCards{}
	return data, c.sklandRequest(request{method: "GET", url: "/api/v1/game/cards"}, true, data)
}
