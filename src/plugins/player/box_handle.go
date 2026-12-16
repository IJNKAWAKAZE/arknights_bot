package player

import (
	"arknights_bot/plugins/skland"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// BoxHandle 我的干员
var BoxHandle = command{
	check: checkRarityList,
	run:   page{template: "Box.tmpl", scale: 1.5, document: "box.jpg"}.show(loadBox),
}.handle

func loadBox(q *query) (any, error) {
	data, _, err := q.loadPlayer()
	if err != nil {
		return nil, err
	}
	return buildBox(data, q.Args)
}

type BoxInfo struct {
	Name  string `json:"name"`
	Chars []Char `json:"chars"`
}

type Char struct {
	CharId        string `json:"charId"`        // 角色id
	SkinId        string `json:"skinId"`        // 皮肤id
	Name          string `json:"name"`          // 名字
	Level         int    `json:"level"`         // 等级
	EvolvePhase   int    `json:"evolvePhase"`   // 精英等级
	PotentialRank int    `json:"potentialRank"` // 潜能等级
	FavorPercent  int    `json:"favorPercent"`  // 亲密度
	Rarity        int    `json:"rarity"`        // 稀有度
	Profession    string `json:"profession"`    // 职业
}

func buildBox(playerData *skland.PlayerData, param string) (BoxInfo, error) {
	var box BoxInfo
	var chars []Char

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
			chars = append(chars, char)
		}
	}

	// 按稀有度、精英等级、级别排序
	sort.Slice(chars, func(i, j int) bool {
		if chars[i].Rarity > chars[j].Rarity {
			return true
		}
		if chars[i].Rarity < chars[j].Rarity {
			return false
		}
		if chars[i].EvolvePhase > chars[j].EvolvePhase {
			return true
		}
		if chars[i].EvolvePhase < chars[j].EvolvePhase {
			return false
		}
		if chars[i].Level > chars[j].Level {
			return true
		}
		if chars[i].Level < chars[j].Level {
			return false
		}
		return chars[i].Profession > chars[j].Profession
	})

	box.Name = playerData.Status.Name
	box.Chars = chars
	if len(box.Chars) == 0 {
		return box, errors.New("无符合干员")
	}

	return box, nil
}

var rarityList = regexp.MustCompile("^[1-6](,[1-6])*$")

// checkRarityList 检查星级参数：空、all 或 5,6 这样的列表
func checkRarityList(args string) string {
	if args == "" || args == "all" || rarityList.MatchString(args) {
		return ""
	}
	return "参数错误"
}

// charName 返回干员名，区分阿米娅的不同形态
func charName(data *skland.PlayerData, charId string) string {
	switch charId {
	case "char_1001_amiya2":
		return "阿米娅(近卫)"
	case "char_1037_amiya3":
		return "阿米娅(医疗)"
	}
	return data.CharInfoMap[charId].Name
}

func filter(param string, rarity int) bool {
	switch param {
	case "":
		if rarity == 5 {
			return true
		}
	case "all":
		return true
	default:
		if rarityList.MatchString(param) {
			nums := strings.Split(param, ",")
			for _, num := range nums {
				r, _ := strconv.Atoi(num)
				if r == rarity+1 {
					return true
				}
			}
		}
	}
	return false
}
