package search

import (
	"arknights_bot/config"
	"arknights_bot/internal/testkit"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

const operatorList = `[
	{"name":"阿米娅","obtainMethod":"主线剧情"},
	{"name":"能天使","obtainMethod":"干员寻访、公开招募"},
	{"name":"W","obtainMethod":"限定寻访"},
	{"name":"重岳","obtainMethod":"限定寻访"}
]`

// loadData 把干员列表放进假的 Redis，敌人列表由假的 wiki 接口返回，然后让搜索数据重新加载
func loadData(t *testing.T, enemyStatus int) {
	redis := testkit.NewRedis(t)
	redis.Set("operatorList", operatorList)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(enemyStatus)
		io.WriteString(w, `[{"name":"源石虫"},{"name":"高能源石虫"},{"name":"W(敌方)"}]`)
	}))
	t.Cleanup(srv.Close)
	viper.Set("api.enemy", srv.URL)
	config.Reload()
	SetDataNeedUpdate()
}

func TestGetOperatorByName(t *testing.T) {
	loadData(t, http.StatusOK)
	cases := map[string]string{
		"能天使":         "能天使", // 完全一致
		"w":           "W",   // 不区分大小写
		"nengtianshi": "能天使", // 全拼
		"amiya":       "阿米娅",
		"nengtian":    "",    // 拼音要写全
		"阿米":          "阿米娅", // 名字的一部分
		"chongyue":    "重岳",  // 多音字，两种读法都能找到
		"zhongyue":    "重岳",
		"不存在的干员":      "",
	}
	for input, want := range cases {
		if got := GetOperatorByName(input).Name; got != want {
			t.Errorf("GetOperatorByName(%q) = %q，应为 %q", input, got, want)
		}
	}
}

func TestGetOperatorsByName(t *testing.T) {
	loadData(t, http.StatusOK)
	names := func(input string) string {
		var list []string
		for _, op := range GetOperatorsByName(input) {
			list = append(list, op.Name)
		}
		sort.Strings(list)
		return strings.Join(list, ",")
	}
	if got := names("天"); got != "能天使" {
		t.Errorf(`搜索"天": %s`, got)
	}
	// 拼音也能搜，写一部分就行
	if got := names("tians"); got != "能天使" {
		t.Errorf(`搜索"tians": %s`, got)
	}
	if got := names("YUE"); got != "重岳" {
		t.Errorf(`搜索"YUE": %s`, got)
	}
	if got := names("a"); got != "能天使,阿米娅" {
		t.Errorf(`搜索"a": %s`, got)
	}
	// 没输入关键字时不列出干员
	if got := names(""); got != "" {
		t.Errorf("空关键字: %s", got)
	}
	if got := names("zzz"); got != "" {
		t.Errorf("不应当有结果: %s", got)
	}
}

func TestRecruitOperatorList(t *testing.T) {
	loadData(t, http.StatusOK)
	list := GetRecruitOperatorList()
	if len(list) != 1 || list[0].Name != "能天使" {
		t.Errorf("公招干员: %+v", list)
	}
}

func TestGetEnemiesByName(t *testing.T) {
	loadData(t, http.StatusOK)
	enemies := GetEnemiesByName("源石虫")
	if len(enemies) != 2 || enemies["源石虫"] == "" || enemies["高能源石虫"] == "" {
		t.Errorf("敌人: %v", enemies)
	}
	if !strings.HasPrefix(enemies["源石虫"], "https://media.prts.wiki/") {
		t.Errorf("头像地址: %s", enemies["源石虫"])
	}
	if got := GetEnemiesByName("w"); len(got) != 1 {
		t.Errorf("搜索不区分大小写: %v", got)
	}
}

// 敌人接口出错时保留上一次加载的数据
func TestEnemyDataKeptWhenReloadFails(t *testing.T) {
	loadData(t, http.StatusOK)
	if len(GetEnemiesByName("源石虫")) != 2 {
		t.Fatal("第一次加载失败")
	}
	loadData(t, http.StatusInternalServerError)
	if len(GetEnemiesByName("源石虫")) != 2 {
		t.Error("重新加载失败后敌人数据被清空了")
	}
	if GetOperatorByName("阿米娅").Name == "" {
		t.Error("干员数据应当照常加载")
	}
}

// 结果太多时只返回前 50 个，名字里直接包含关键字的排在前面
func TestGetOperatorsByNameLimit(t *testing.T) {
	loadData(t, http.StatusOK)
	var list []string
	for i := 0; i < 80; i++ {
		list = append(list, fmt.Sprintf(`{"name":"安%d"}`, i))
	}
	list = append(list, `{"name":"AN-94"}`)
	config.GoRedis.Set(config.GoRedis.Context(), "operatorList", "["+strings.Join(list, ",")+"]", 0)
	SetDataNeedUpdate()

	found := GetOperatorsByName("an")
	if len(found) != 50 {
		t.Fatalf("返回了 %d 个", len(found))
	}
	if found[0].Name != "AN-94" {
		t.Errorf("名字匹配的应当排在最前面，现在是 %s", found[0].Name)
	}
}
