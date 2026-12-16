package player

import (
	"arknights_bot/plugins/skland"
	"errors"
)

// StateHandle 当前状态
var StateHandle = command{
	cnOnly: true,
	run:    page{template: "State.tmpl", scale: 1}.show(loadState),
}.handle

func loadState(q *query) (any, error) {
	data, skAccount, err := q.loadPlayer()
	if err != nil {
		return nil, err
	}
	state, _, err := skland.GetPlayerStatistic(q.UID, skAccount, q.Account.ServerName)
	if err != nil {
		return nil, err
	}
	if state == nil {
		return nil, errors.New("森空岛未返回状态数据")
	}
	state.Avatar = data.Status.Secretary.SkinID
	return state, nil
}
