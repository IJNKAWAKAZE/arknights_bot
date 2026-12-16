package player

import (
	"arknights_bot/plugins/skland"
	"arknights_bot/utils/repo"
	"errors"
)

func (q *query) sklandAccount() skland.Account {
	var a skland.Account
	a.Hypergryph.Token = q.Account.HypergryphToken
	a.Skland.Token = q.Account.SklandToken
	a.Skland.Cred = q.Account.SklandCred
	return a
}

// loadPlayer 获取玩家数据，成功后同步玩家名称。
// 返回的森空岛账号带有刷新后的凭据，后续请求应使用它。
func (q *query) loadPlayer() (*skland.PlayerData, skland.Account, error) {
	data, skAccount, err := skland.GetPlayerInfo(q.UID, q.sklandAccount(), q.Account.ServerName)
	if err != nil {
		return nil, skAccount, err
	}
	if data == nil {
		return nil, skAccount, errors.New("森空岛未返回角色数据")
	}
	repo.UpdatePlayerName(q.UID, data.Status.Name)
	return data, skAccount, nil
}

// loadCultivate 获取养成数据（技能、模组、仓库）
func (q *query) loadCultivate(skAccount skland.Account) (*skland.PlayerCultivate, error) {
	data, err := skland.GetPlayerCultivate(q.UID, skAccount, q.Account.ServerName)
	if err != nil {
		return nil, err
	}
	if data == nil {
		return nil, errors.New("森空岛未返回养成数据")
	}
	return data, nil
}

// loadPlayerCultivate 同时获取玩家数据和养成数据
func (q *query) loadPlayerCultivate() (*skland.PlayerData, *skland.PlayerCultivate, error) {
	data, skAccount, err := q.loadPlayer()
	if err != nil {
		return nil, nil, err
	}
	cultivate, err := q.loadCultivate(skAccount)
	return data, cultivate, err
}
