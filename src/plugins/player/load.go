package player

import (
	"arknights_bot/plugins/skland"
	"arknights_bot/utils/repo"
)

// loadPlayer 获取玩家数据，成功后同步玩家名称
func (q *query) loadPlayer() (*skland.PlayerData, error) {
	data, err := q.Skland.PlayerInfo(q.UID)
	if err != nil {
		return nil, err
	}
	repo.UpdatePlayerName(q.UID, data.Status.Name)
	return data, nil
}

// loadPlayerCultivate 同时获取玩家数据和养成数据
func (q *query) loadPlayerCultivate() (*skland.PlayerData, *skland.PlayerCultivate, error) {
	data, err := q.loadPlayer()
	if err != nil {
		return nil, nil, err
	}
	cultivate, err := q.Skland.Cultivate(q.UID)
	return data, cultivate, err
}
