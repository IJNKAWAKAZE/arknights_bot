package system

import (
	"arknights_bot/config"
	"arknights_bot/utils/cache"
	"arknights_bot/utils/model"
	"arknights_bot/utils/search"
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"
	"time"
)

// headhunt 模拟一次十连。
// Redis 里的 headhunt:<用户> 记录距离上次抽到六星已经抽了多少次，用来计算保底。
func headhunt(userId int64) []model.Operator {
	key := fmt.Sprintf("headhunt:%d", userId)
	// 先原子地加上这次的 10 抽，避免同一用户在两个会话里同时抽卡时互相覆盖
	total := cache.RedisIncrBy(key, 10)
	times := 0
	if total >= 10 {
		times = int(total - 10)
	}

	var operators []model.Operator
	for i := 0; i < 10; i++ {
		rank := rollRank(times)
		if rank == 6 {
			times = 0
		} else {
			times++
		}
		char := search.GetOperatorByName(randChar(rank))
		operators = append(operators, model.Operator{
			Name:       char.Name,
			Profession: char.Profession,
			Rarity:     char.Rarity,
			ThumbURL:   char.ThumbURL,
		})
	}
	// 抽到过六星时 times 被清零过，把 Redis 里的计数改成实际的值
	if total >= 10 && int64(times) != total {
		cache.RedisIncrBy(key, int64(times)-total)
	}
	return operators
}

// rollRank 抽出一个星级，times 是距离上次抽到六星已经抽了多少次
func rollRank(times int) int {
	// 愚人节全是三星
	if _, month, day := time.Now().Date(); month == time.April && day == 1 {
		return 3
	}
	six := sixStarProb(times)
	roll := float64(getRandomInt(0, 9999)) / 100 // 0.00 ~ 99.99
	if roll < six {
		return 6
	}
	// 剩下的概率按 8 : 50 : 40 分给五星、四星、三星
	rest := (roll - six) / (100 - six) * 98
	switch {
	case rest < 8:
		return 5
	case rest < 58:
		return 4
	}
	return 3
}

// sixStarProb 返回抽到六星的概率（百分比）。
// 平时是 2%，超过 50 次没出六星后每多一次加 2%。
func sixStarProb(times int) float64 {
	if times <= 50 {
		return 2
	}
	return min(float64((times-49)*2), 100)
}

// getRandomInt 返回 min 到 max 之间（含两端）的随机整数
func getRandomInt(min, max int64) int64 {
	r, _ := rand.Int(rand.Reader, big.NewInt(max-min+1))
	return r.Int64() + min
}

// randChar 抽一个指定星级的干员：先按 UP 概率决定出不出 UP，没出 UP 再从常驻池里抽
func randChar(rank int) string {
	cfg := config.Get()
	upWeight := 50
	if rank == 6 {
		upWeight = cfg.Headhunt.UpWeight
	}
	upProb := int64(upWeight * 100) // 万分比
	if (rank == 5 || rank == 6) && getRandomInt(1, 10000) <= upProb {
		return randomChar(cfg.PoolUP[rank])
	}
	// 有第二个六星 UP 时，剩下的概率里它占六分之五
	if rank == 6 && cfg.PoolUP[7] != "empty" {
		rest := 10000 - upProb
		if getRandomInt(1, rest) <= rest/6*5 {
			return randomChar(cfg.PoolUP[7])
		}
	}
	return randomChar(cfg.Pool[rank])
}

func randomChar(charStr string) string {
	chars := strings.Split(charStr, "/")
	r := getRandomInt(0, int64(len(chars)-1))
	return chars[r]
}
