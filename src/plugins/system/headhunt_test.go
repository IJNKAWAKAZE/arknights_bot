package system

import (
	"arknights_bot/config"
	"arknights_bot/internal/testkit"
	"arknights_bot/utils/search"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/spf13/viper"
)

func TestSixStarProb(t *testing.T) {
	cases := map[int]float64{0: 2, 50: 2, 51: 4, 60: 22, 98: 98, 99: 100, 150: 100}
	for times, want := range cases {
		if got := sixStarProb(times); got != want {
			t.Errorf("sixStarProb(%d) = %v，应为 %v", times, got, want)
		}
	}
}

func skipOnAprilFools(t *testing.T) {
	if _, month, day := time.Now().Date(); month == time.April && day == 1 {
		t.Skip("愚人节全是三星")
	}
}

// 抽很多次，各星级出现的比例应当接近 2% / 8% / 50% / 40%
func TestRollRankDistribution(t *testing.T) {
	skipOnAprilFools(t)
	const n = 100000
	count := map[int]int{}
	for i := 0; i < n; i++ {
		count[rollRank(0)]++
	}
	want := map[int]float64{6: 2, 5: 8, 4: 50, 3: 40}
	for rank, percent := range want {
		got := float64(count[rank]) / n * 100
		if got < percent-1 || got > percent+1 {
			t.Errorf("%d 星占 %.2f%%，应当接近 %v%%", rank, got, percent)
		}
	}
	// 保底拉满时必出六星
	for i := 0; i < 100; i++ {
		if rank := rollRank(99); rank != 6 {
			t.Fatalf("保底时抽出了 %d 星", rank)
		}
	}
}

// 保底计数：没出六星时每次十连加 10，出了六星就从那一抽重新数
func TestHeadhuntPityCounter(t *testing.T) {
	skipOnAprilFools(t)
	redis := testkit.NewRedis(t)
	redis.Set("operatorList", `[{"name":"六星甲","rarity":5},{"name":"五星甲","rarity":4},{"name":"四星甲","rarity":3},{"name":"三星甲","rarity":2}]`)
	enemies := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, `[]`) }))
	t.Cleanup(enemies.Close)
	viper.Set("api.enemy", enemies.URL)
	for key, name := range map[string]string{
		"pool_up_6": "六星甲", "pool_up_6_1": "empty", "pool_up_5": "五星甲",
		"pool_6": "六星甲", "pool_5": "五星甲", "pool_4": "四星甲", "pool_3": "三星甲",
	} {
		viper.Set("headhunt."+key, name)
	}
	config.Reload()
	search.SetDataNeedUpdate()

	counter := func() int {
		n, _ := config.GoRedis.Get(config.GoRedis.Context(), "headhunt:7").Int()
		return n
	}
	// 根据抽到的结果算出计数应该是多少
	expected := func(before int, pulls []string) int {
		times := before
		for _, name := range pulls {
			if name == "六星甲" {
				times = 0
			} else {
				times++
			}
		}
		return times
	}
	names := func() []string {
		var list []string
		for _, op := range headhunt(7) {
			list = append(list, op.Name)
		}
		return list
	}

	for round := 0; round < 30; round++ {
		before := counter()
		pulls := names()
		if len(pulls) != 10 {
			t.Fatalf("十连抽出了 %d 个", len(pulls))
		}
		if want := expected(before, pulls); counter() != want {
			t.Fatalf("第 %d 次十连 %v：计数从 %d 变成 %d，应为 %d", round+1, pulls, before, counter(), want)
		}
	}

	// 已经 99 次没出六星，下一抽必出，之后计数重新开始
	redis.Set("headhunt:7", "99")
	pulls := names()
	if pulls[0] != "六星甲" {
		t.Errorf("保底没有生效: %v", pulls)
	}
	if counter() >= 10 {
		t.Errorf("出六星后计数应当清零重数，现在是 %d", counter())
	}
}
