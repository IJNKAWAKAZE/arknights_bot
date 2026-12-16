package player

import (
	"arknights_bot/plugins/skland"
	"arknights_bot/utils/hashutil"
	"arknights_bot/utils/httpx"
	"errors"
	"fmt"
	"github.com/spf13/viper"
	"github.com/tidwall/gjson"
	"log"
	"sort"
	"strconv"
	"sync"
)

// DepotHandle 我的仓库
var DepotHandle = command{
	cnOnly: true,
	run:    page{template: "Depot.tmpl", scale: 1.5, document: "depot.jpg"}.show(loadDepot),
}.handle

type DepotItem struct {
	Name   string `json:"name"`
	Count  string `json:"count"`
	Icon   string `json:"icon"`
	SortId int64  `json:"sortId"`
}

type ItemTable struct {
	Name   string `json:"name"`
	SortId int64  `json:"sortId"`
}

func loadDepot(q *query) (any, error) {
	items, err := itemTable()
	if err != nil {
		log.Println("获取道具数据失败:", err)
		return nil, errors.New("道具数据加载失败，请稍后重试。")
	}
	cultivate, err := q.loadCultivate(q.sklandAccount())
	if err != nil {
		return nil, err
	}
	return buildDepot(cultivate, items), nil
}

var (
	itemMu  sync.Mutex
	itemMap map[string]ItemTable
)

// itemTable 返回道具表。首次使用时下载，失败不缓存，下次查询会重试。
func itemTable() (map[string]ItemTable, error) {
	itemMu.Lock()
	defer itemMu.Unlock()
	if itemMap != nil {
		return itemMap, nil
	}
	body, err := httpx.Get(viper.GetString("api.item_table"))
	if err != nil {
		return nil, err
	}
	items := make(map[string]ItemTable)
	gjson.GetBytes(body, "items").ForEach(func(key, value gjson.Result) bool {
		items[key.String()] = ItemTable{
			Name:   value.Get("name").String(),
			SortId: value.Get("sortId").Int(),
		}
		return true
	})
	if len(items) == 0 {
		return nil, errors.New("道具表为空")
	}
	itemMap = items
	return items, nil
}

func buildDepot(playerCultivate *skland.PlayerCultivate, items map[string]ItemTable) []DepotItem {
	var depotItems []DepotItem
	for _, item := range playerCultivate.Items {
		if item.Count != "0" {
			var depotItem DepotItem
			depotItem.Name = items[item.ID].Name
			depotItem.Count = item.Count
			count, _ := strconv.Atoi(depotItem.Count)
			if count >= 10000 {
				depotItem.Count = strconv.Itoa(count/10000) + "万"
			}
			depotItem.SortId = items[item.ID].SortId
			// 图标
			paintingName := fmt.Sprintf("道具_带框_%s.png", depotItem.Name)
			m := hashutil.Md5(paintingName)
			path := "https://media.prts.wiki/thumb" + fmt.Sprintf("/%s/%s/", m[:1], m[:2])
			depotItem.Icon = path + paintingName + "/75px-" + paintingName
			depotItems = append(depotItems, depotItem)
		}
	}
	sort.Slice(depotItems, func(i, j int) bool {
		return depotItems[i].SortId < depotItems[j].SortId
	})
	return depotItems
}
