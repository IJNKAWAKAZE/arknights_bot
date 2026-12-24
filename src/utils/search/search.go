// Package search 提供干员和敌人的查找。
// 干员列表来自 Redis（由数据源更新写入），敌人列表来自 wiki 接口，都在第一次用到时加载到内存。
package search

import (
	"arknights_bot/config"
	"arknights_bot/utils/cache"
	"arknights_bot/utils/hashutil"
	"arknights_bot/utils/httpx"
	"arknights_bot/utils/localassets"
	"arknights_bot/utils/model"
	"arknights_bot/utils/pinyin"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"

	"github.com/tidwall/gjson"
)

// enemy 是一个敌人的名字和头像地址
type enemy struct {
	name   string
	avatar string
}

var (
	// dataMu 保护下面这些数据，防止重新加载期间读到一半新一半旧的内容
	dataMu sync.RWMutex
	// DataNeedUpdate 为 true 时，下次查找前会重新加载数据
	DataNeedUpdate = true

	operators           []model.Operator
	operatorKeys        [][]string                // 每个干员名字的全部拼音写法，下标和 operators 对应
	operatorMap         map[string]model.Operator // 名字或拼音（小写）→ 干员，用于完全匹配
	recruitOperatorList []model.Operator          // 能在公开招募里出现的干员
	enemies             []enemy
)

// SetDataNeedUpdate 标记数据需要重新加载（数据源更新完成后调用）
func SetDataNeedUpdate() {
	dataMu.Lock()
	DataNeedUpdate = true
	dataMu.Unlock()
}

// ensureData 在数据需要更新时重新加载
func ensureData() {
	dataMu.RLock()
	need := DataNeedUpdate
	dataMu.RUnlock()
	if !need {
		return
	}
	dataMu.Lock()
	defer dataMu.Unlock()
	// 等锁的时候可能已经被别人加载过了
	if DataNeedUpdate {
		updateData()
	}
}

// updateData 重新加载干员和敌人数据，调用时必须已经持有写锁
func updateData() {
	operators = nil
	json.Unmarshal([]byte(cache.RedisGet("operatorList")), &operators)

	operatorKeys = make([][]string, len(operators))
	operatorMap = make(map[string]model.Operator)
	recruitOperatorList = nil
	for i, operator := range operators {
		operatorMap[strings.ToLower(operator.Name)] = operator
		operatorKeys[i] = pinyinKeys(operator.Name)
		for _, key := range operatorKeys[i] {
			// 拼音相同的干员，保留排在前面的那个
			if _, exists := operatorMap[key]; !exists {
				operatorMap[key] = operator
			}
		}
		if strings.Contains(operator.ObtainMethod, "公开招募") {
			recruitOperatorList = append(recruitOperatorList, operator)
		}
	}

	list, err := fetchEnemies()
	if err != nil {
		// 敌人数据拿不到时保留上次的数据
		log.Println("敌人数据加载失败:", err)
	} else {
		enemies = list
	}
	DataNeedUpdate = false
}

// pinyinKeys 返回一段文字的全部拼音写法（小写、不带声调、连在一起）。
// 有多音字时每种读法都算，比如"重岳"得到 zhongyue 和 chongyue。
func pinyinKeys(text string) []string {
	args := pinyin.NewArgs()
	args.Style = pinyin.Normal
	args.Heteronym = true

	keys := []string{""}
	for _, readings := range pinyin.NameVariations(text, args) {
		var next []string
		for _, key := range keys {
			for _, reading := range readings {
				next = append(next, key+strings.ToLower(reading))
			}
		}
		keys = next
	}
	return keys
}

func fetchEnemies() ([]enemy, error) {
	body, err := httpx.Get(config.Get().API.Enemy)
	if err != nil {
		return nil, err
	}
	var list []enemy
	for _, item := range gjson.ParseBytes(body).Array() {
		name := item.Get("name").String()
		file := fmt.Sprintf("头像_敌人_%s.png", name)
		m := hashutil.Md5(file)
		avatar := fmt.Sprintf("https://media.prts.wiki/%s/%s/", m[:1], m[:2]) + localassets.EscapePath(file)
		list = append(list, enemy{name: name, avatar: avatar})
	}
	return list, nil
}

// GetOperators 返回全部干员
func GetOperators() []model.Operator {
	ensureData()
	dataMu.RLock()
	defer dataMu.RUnlock()
	return operators
}

// GetRecruitOperatorList 返回能在公开招募里出现的干员
func GetRecruitOperatorList() []model.Operator {
	ensureData()
	dataMu.RLock()
	defer dataMu.RUnlock()
	return recruitOperatorList
}

// GetOperatorByName 按名字找一个干员：先找名字或拼音完全一致的（同音字也算），
// 找不到再找名字里包含这段文字的。都找不到时返回的干员 Name 为空。
func GetOperatorByName(name string) model.Operator {
	ensureData()
	dataMu.RLock()
	defer dataMu.RUnlock()

	lowerName := strings.ToLower(name)
	if op, ok := operatorMap[lowerName]; ok {
		return op
	}
	for _, key := range pinyinKeys(name) {
		if op, ok := operatorMap[key]; ok {
			return op
		}
	}
	for _, op := range operators {
		if strings.Contains(strings.ToLower(op.Name), lowerName) {
			return op
		}
	}
	return model.Operator{}
}

// maxResults 是一次搜索最多返回的干员数。Telegram 的内联查询一次最多显示 50 条结果。
const maxResults = 50

// GetOperatorsByName 找出名字或拼音里包含这段文字的干员，用于内联搜索。
// 名字匹配的排在前面，最多返回 maxResults 个；关键字为空时不返回结果。
func GetOperatorsByName(name string) []model.Operator {
	ensureData()
	dataMu.RLock()
	defer dataMu.RUnlock()

	keyword := strings.ToLower(strings.TrimSpace(name))
	if keyword == "" {
		return nil
	}
	var byName, byPinyin []model.Operator
	for i, op := range operators {
		if strings.Contains(strings.ToLower(op.Name), keyword) {
			byName = append(byName, op)
		} else if containsAny(operatorKeys[i], keyword) {
			byPinyin = append(byPinyin, op)
		}
	}
	found := append(byName, byPinyin...)
	if len(found) > maxResults {
		found = found[:maxResults]
	}
	return found
}

func containsAny(list []string, keyword string) bool {
	for _, s := range list {
		if strings.Contains(s, keyword) {
			return true
		}
	}
	return false
}

// GetEnemiesByName 找出名字里包含这段文字的敌人，返回 名字 → 头像地址。
// 关键字为空时不返回结果。
func GetEnemiesByName(name string) map[string]string {
	ensureData()
	dataMu.RLock()
	defer dataMu.RUnlock()

	found := make(map[string]string)
	keyword := strings.ToLower(name)
	if keyword == "" {
		return found
	}
	for _, e := range enemies {
		if strings.Contains(strings.ToLower(e.name), keyword) {
			found[e.name] = e.avatar
		}
	}
	return found
}

// EnemyAvatarURLs 返回已经加载的敌人头像地址（数据还没加载时返回空，不触发加载）
func EnemyAvatarURLs() []string {
	dataMu.RLock()
	defer dataMu.RUnlock()
	if DataNeedUpdate {
		return nil
	}
	urls := make([]string, 0, len(enemies))
	for _, e := range enemies {
		urls = append(urls, e.avatar)
	}
	return urls
}
