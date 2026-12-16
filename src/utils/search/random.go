package search

import (
	"arknights_bot/utils/model"
	"math/rand/v2"
)

// RandomOperators 随机抽取 n 个有立绘的不重复干员，数据不足时返回的数量会少于 n
func RandomOperators(n int) []model.Operator {
	pool := GetOperators()
	picked := make([]model.Operator, 0, n)
	for _, i := range rand.Perm(len(pool)) {
		if len(picked) == n {
			break
		}
		if len(pool[i].Skins) > 0 && pool[i].Skins[0].Url != "" {
			picked = append(picked, pool[i])
		}
	}
	return picked
}
