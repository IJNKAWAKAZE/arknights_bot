package player

import (
	"arknights_bot/plugins/skland"
	"arknights_bot/utils/model"
	"arknights_bot/utils/search"
	"errors"
	"sort"
)

// MissingHandle 未获取干员
var MissingHandle = command{
	cnOnly: cnOperatorList,
	check:  checkRarityList,
	run:    page{template: "Missing.tmpl", scale: 1.5, document: "missing.jpg"}.show(loadMissing),
}.handle

func loadMissing(q *query) (any, error) {
	data, err := q.loadPlayer()
	if err != nil {
		return nil, err
	}
	return buildMissing(data, search.GetOperators(), q.Args)
}

type MissingInfo struct {
	Name  string        `json:"name"`
	Chars []MissingChar `json:"chars"`
}

type MissingChar struct {
	SkinId     string `json:"skinId"`     // 皮肤id
	Name       string `json:"name"`       // 名字
	Rarity     int    `json:"rarity"`     // 稀有度
	Profession string `json:"profession"` // 职业
}

func buildMissing(playerData *skland.PlayerData, operatorList []model.Operator, param string) (MissingInfo, error) {
	var missingInfo MissingInfo
	var chars []MissingChar
	myOperators := make(map[string]Char)

	for _, c := range playerData.Chars {
		rarity := playerData.CharInfoMap[c.CharID].Rarity
		if filter(param, rarity) {
			name := charName(playerData, c.CharID)
			char := Char{
				CharId:        c.CharID,
				SkinId:        c.SkinID,
				Name:          name,
				Level:         c.Level,
				EvolvePhase:   c.EvolvePhase,
				PotentialRank: c.PotentialRank,
				FavorPercent:  c.FavorPercent,
				Rarity:        rarity,
				Profession:    playerData.CharInfoMap[c.CharID].Profession,
			}
			myOperators[name] = char
		}
	}

	for _, operator := range operatorList {
		name := operator.Name
		rarity := operator.Rarity
		if filter(param, rarity) {
			if _, has := myOperators[name]; !has {
				char := MissingChar{
					SkinId:     operator.ThumbURL,
					Name:       name,
					Rarity:     rarity,
					Profession: operator.Profession,
				}
				chars = append(chars, char)
			}
		}
	}

	// 按稀有度、职业排序
	sort.Slice(chars, func(i, j int) bool {
		if chars[i].Rarity > chars[j].Rarity {
			return true
		}
		if chars[i].Rarity < chars[j].Rarity {
			return false
		}
		return chars[i].Profession > chars[j].Profession
	})

	missingInfo.Name = playerData.Status.Name
	missingInfo.Chars = chars
	if len(missingInfo.Chars) == 0 {
		return missingInfo, errors.New("你什么都不缺")
	}

	return missingInfo, nil
}
