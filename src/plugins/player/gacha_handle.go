package player

import (
	"arknights_bot/config"
	"arknights_bot/plugins/account"
	"arknights_bot/plugins/skland"
	"arknights_bot/utils/repo"
	"arknights_bot/utils/search"
	"errors"
	"fmt"
	gonanoid "github.com/matoous/go-nanoid/v2"
	"strconv"
	"time"
)

// GachaHandle 抽卡记录
var GachaHandle = command{
	cnOnly: true,
	run:    page{template: "Gacha.tmpl", scale: 1.5, waitMs: 3000, document: "gacha.jpg"}.show(loadGacha),
}.handle

type UserGacha struct {
	Id         string    `json:"id" gorm:"primaryKey"`
	UserName   string    `json:"userName"`
	UserNumber int64     `json:"userNumber"`
	Uid        string    `json:"uid"`
	PoolName   string    `json:"poolName"`
	PoolOrder  int       `json:"poolOrder"`
	CharName   string    `json:"charName"`
	IsNew      bool      `json:"isNew"`
	Rarity     int64     `json:"rarity"`
	Ts         int64     `json:"ts"`
	CreateTime time.Time `json:"createTime" gorm:"autoCreateTime"`
	UpdateTime time.Time `json:"updateTime" gorm:"autoUpdateTime"`
	Remark     string    `json:"remark"`
}

type GachaLog struct {
	Name      string      `json:"name"`
	Total     int         `json:"total"`
	PoolCount []PoolCount `json:"poolCount"`
	Star6     int         `json:"star6"`
	Star5     int         `json:"star5"`
	Star4     int         `json:"star4"`
	Star3     int         `json:"star3"`
	Avg6      float64     `json:"avg6"`
	Avg5      float64     `json:"avg5"`
	Avg4      float64     `json:"avg4"`
	Avg3      float64     `json:"avg3"`
	Chars     []GachaChar `json:"chars"`
	Star6Info []Star6Info `json:"Star6Info"`
	BegTime   int64       `json:"begTime"`
	EndTime   int64       `json:"endTime"`
}

type GachaChar struct {
	PoolName string `json:"poolName"`
	CharName string `json:"charName"`
	Avatar   string `json:"avatar"`
	IsNew    bool   `json:"isNew"`
	Rarity   int64  `json:"rarity"`
	Ts       int64  `json:"ts"`
}
type Star6Info struct {
	Name      string `json:"name"`
	Avatar    string `json:"avatar"`
	Ts        int64  `json:"ts"`
	Count     int    `json:"count"`
	IsNew     bool   `json:"isNew"`
	PoolName  string `json:"poolName"`
	PoolOrder int    `json:"poolOrder"`
}

type PoolCount struct {
	PoolName  string `json:"poolName"`
	PoolCount int    `json:"count"`
}

func loadGacha(q *query) (any, error) {
	if err := syncGacha(q); err != nil {
		return nil, err
	}
	userId := q.Account.UserNumber
	var records []UserGacha
	if err := checkDB(repo.GetUserGacha(userId, q.UID).Scan(&records)); err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, errors.New("不存在抽卡记录。")
	}
	var userPlayer account.UserPlayer
	if err := checkDB(repo.GetPlayerByUserId(userId, q.UID).Scan(&userPlayer)); err != nil {
		return nil, err
	}
	var poolCount []PoolCount
	if err := checkDB(repo.GetUserPoolCount(userId, q.UID).Scan(&poolCount)); err != nil {
		return nil, err
	}
	avatar := func(name string) string { return search.GetOperatorByName(name).Avatar }
	return buildGacha(records, poolCount, userPlayer.PlayerName, avatar), nil
}

// syncGacha 把上次查询之后的新抽卡记录保存到数据库
func syncGacha(q *query) error {
	chars, err := skland.GetPlayerGacha(q.Account.HypergryphToken, q.UID)
	if err != nil {
		return err
	}
	var lastUpdate int64
	if err := checkDB(config.DBEngine.Raw("select ts from user_gacha where user_number = ? and uid = ? order by ts desc limit 1", q.Account.UserNumber, q.UID).Scan(&lastUpdate)); err != nil {
		return err
	}
	for _, c := range chars {
		if c.Ts <= lastUpdate {
			continue
		}
		id, err := gonanoid.New(32)
		if err != nil {
			return err
		}
		record := UserGacha{
			Id:         id,
			UserName:   q.Account.UserName,
			UserNumber: q.Account.UserNumber,
			Uid:        q.UID,
			PoolName:   c.PoolName,
			PoolOrder:  c.PoolOrder,
			CharName:   c.Name,
			IsNew:      c.IsNew,
			Rarity:     c.Rarity,
			Ts:         c.Ts,
		}
		if err := checkDB(config.DBEngine.Table("user_gacha").Create(&record)); err != nil {
			return err
		}
	}
	return nil
}

// buildGacha 统计抽卡记录，userGacha 按时间从新到旧排列且不能为空；
// avatar 按干员名返回头像地址
func buildGacha(userGacha []UserGacha, poolCount []PoolCount, playerName string, avatar func(name string) string) GachaLog {
	var gachaLog GachaLog
	var gachaChars []GachaChar
	var star6Info []Star6Info
	var PoolMap = make(map[string][]UserGacha)

	star6 := 0
	star5 := 0
	star4 := 0
	star3 := 0

	for i := range userGacha {
		var gachaChar GachaChar
		gachaChar.PoolName = userGacha[i].PoolName
		gachaChar.CharName = userGacha[i].CharName
		gachaChar.IsNew = userGacha[i].IsNew
		gachaChar.Rarity = userGacha[i].Rarity
		gachaChar.Ts = userGacha[i].Ts

		c := userGacha[len(userGacha)-i-1]
		operatorList := PoolMap[c.PoolName]
		PoolMap[c.PoolName] = append(operatorList, c)
		switch c.Rarity {
		case 5:
			star6++
			star6Info = append(star6Info, Star6Info{
				Name:      c.CharName,
				Count:     0,
				Ts:        c.Ts,
				IsNew:     c.IsNew,
				PoolName:  c.PoolName,
				PoolOrder: c.PoolOrder,
			})
		case 4:
			star5++
		case 3:
			star4++
		case 2:
			star3++
		}
		gachaChars = append(gachaChars, gachaChar)
	}

	total := len(userGacha)
	gachaLog.Total = total
	gachaLog.Star6 = star6
	gachaLog.Star5 = star5
	gachaLog.Star4 = star4
	gachaLog.Star3 = star3
	gachaLog.Avg6, _ = strconv.ParseFloat(fmt.Sprintf("%.2f", float64(total)/float64(star6)), 64)
	gachaLog.Avg5, _ = strconv.ParseFloat(fmt.Sprintf("%.2f", float64(total)/float64(star5)), 64)
	gachaLog.Avg4, _ = strconv.ParseFloat(fmt.Sprintf("%.2f", float64(total)/float64(star4)), 64)
	gachaLog.Avg3, _ = strconv.ParseFloat(fmt.Sprintf("%.2f", float64(total)/float64(star3)), 64)

	gachaLog.Chars = gachaChars
	if len(gachaChars) > 20 {
		gachaLog.Chars = gachaChars[:20]
	}
	for i := range gachaLog.Chars {
		gachaLog.Chars[i].Avatar = avatar(gachaLog.Chars[i].CharName)
	}
	gachaLog.BegTime = userGacha[len(userGacha)-1].Ts
	gachaLog.EndTime = userGacha[0].Ts

	gachaLog.Name = playerName

	count := 1
	for k, v := range PoolMap {
		count = 1
		for i, s := range v {
			if s.Rarity == 5 {
				PoolMap[k][i].Remark = strconv.Itoa(count)
				count = 1
				continue
			}
			count++
		}
	}

	for i, s6 := range star6Info {
		for _, m := range PoolMap[s6.PoolName] {
			if s6.Name == m.CharName && s6.Ts == m.Ts && s6.PoolOrder == m.PoolOrder {
				star6Info[i].Count, _ = strconv.Atoi(m.Remark)
			}
		}
	}
	for i, j := 0, len(star6Info)-1; i < j; i, j = i+1, j-1 {
		star6Info[i], star6Info[j] = star6Info[j], star6Info[i]
	}
	gachaLog.Star6Info = star6Info
	if len(star6Info) > 20 {
		gachaLog.Star6Info = star6Info[:20]
	}
	for i := range gachaLog.Star6Info {
		gachaLog.Star6Info[i].Avatar = avatar(gachaLog.Star6Info[i].Name)
	}

	gachaLog.PoolCount = poolCount
	if len(poolCount) > 10 {
		gachaLog.PoolCount = poolCount[len(poolCount)-10:]
	}

	return gachaLog
}
