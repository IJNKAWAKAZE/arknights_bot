package player

import (
	"arknights_bot/plugins/skland"
	"errors"
	"regexp"
	"sort"
)

// BoxDetailHandle 干员详情
var BoxDetailHandle = command{
	cnOnly: globalNotAdapted,
	check:  checkRarity,
	run:    page{template: "BoxDetail.tmpl", scale: 1.5, document: "box_detail.jpg"}.show(loadBoxDetail),
}.handle

var singleRarity = regexp.MustCompile("^[1-6]$")

func checkRarity(args string) string {
	if args == "" || singleRarity.MatchString(args) {
		return ""
	}
	return "参数错误"
}

func loadBoxDetail(q *query) (any, error) {
	data, cultivate, err := q.loadPlayerCultivate()
	if err != nil {
		return nil, err
	}
	list := buildBoxDetail(data, cultivate, q.Args)
	if len(list) == 0 {
		return nil, errors.New("无符合干员")
	}
	return list, nil
}

type Detail struct {
	Name          string  `json:"name"`
	Id            string  `json:"id"`
	Rarity        int     `json:"rarity"`
	Level         int     `json:"level"`
	EvolvePhase   int     `json:"evolvePhase"`
	PotentialRank int     `json:"potentialRank"`
	Skills        []Skill `json:"skills"`
	Equips        []Equip `json:"equips"`
}

type Skill struct {
	Id    string `json:"id"`
	Level int    `json:"level"`
}

type Equip struct {
	Id    string `json:"id"`
	Level int    `json:"level"`
}

func buildBoxDetail(playerData *skland.PlayerData, playerCultivate *skland.PlayerCultivate, param string) []Detail {
	var detailList []Detail
	for _, char := range playerCultivate.Characters {
		rarity := playerData.CharInfoMap[char.ID].Rarity
		if filter(param, rarity) {
			var detail Detail
			name := charName(playerData, char.ID)
			detail.Name = name
			for _, c := range playerData.Chars {
				if char.ID == c.CharID {
					detail.Id = c.SkinID
				}
			}
			detail.Rarity = rarity
			detail.Level = char.Level
			detail.EvolvePhase = char.EvolvePhase
			detail.PotentialRank = char.PotentialRank
			var skills []Skill
			for _, sk := range char.Skills {
				var skill Skill
				if sk.Level == 0 {
					skill.Level = char.MainSkillLevel
				} else {
					skill.Level = sk.Level + 7
				}
				skill.Id = sk.ID
				skills = append(skills, skill)
			}
			detail.Skills = skills
			var equips []Equip
			for _, eq := range char.Equips {
				var equip Equip
				if eq.Level == 0 {
					continue
				}
				equip.Id = playerData.EquipmentInfoMap[eq.ID].TypeIcon
				equip.Level = eq.Level
				equips = append(equips, equip)
			}
			detail.Equips = equips
			detailList = append(detailList, detail)
		}
	}
	sort.Slice(detailList, func(i, j int) bool {
		if detailList[i].EvolvePhase > detailList[j].EvolvePhase {
			return true
		}
		if detailList[i].EvolvePhase < detailList[j].EvolvePhase {
			return false
		}
		if detailList[i].Level > detailList[j].Level {
			return true
		}
		if detailList[i].Level < detailList[j].Level {
			return false
		}
		return detailList[i].Rarity > detailList[j].Rarity
	})
	return detailList
}
