package apremind

import (
	"arknights_bot/internal/testkit"
	"arknights_bot/plugins/skland"
	"arknights_bot/utils/model"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestRemindEveryPlayerOnce(t *testing.T) {
	tg := testkit.NewTelegram(t)
	testkit.NewRedis(t)
	enabled := true
	testkit.NewDB(t, func(query string, args []any) ([]testkit.Row, error) {
		switch {
		case strings.Contains(query, "user_ap_remind"):
			if !enabled {
				return nil, nil
			}
			return []testkit.Row{{"user_number": int64(7), "ap_threshold": int64(80)}}, nil
		case strings.Contains(query, "user_account"):
			return []testkit.Row{{"id": "a", "hypergryph_token": "t"}}, nil
		}
		return []testkit.Row{{"uid": "1", "player_name": "甲"}, {"uid": "2", "player_name": "乙"}, {"uid": "3", "player_name": "丙"}}, nil
	})
	ap := map[string]int{"1": 50, "2": 90}
	old := getPlayerInfo
	getPlayerInfo = func(_ model.UserAccount, uid string) (*skland.PlayerData, error) {
		current, ok := ap[uid]
		if !ok {
			return nil, errors.New("token失效")
		}
		pd := &skland.PlayerData{}
		pd.Status.Ap.Current, pd.Status.Ap.Max, pd.Status.Ap.LastApAddTime = current, 100, int(time.Now().Unix())
		return pd, nil
	}
	t.Cleanup(func() { getPlayerInfo = old })
	s := &apScheduler{stop: make(chan struct{})}
	check := func(want string) time.Duration {
		t.Helper()
		tg.Reset()
		next, ok := s.checkUser(7)
		if !ok {
			t.Fatal("用户应继续检查")
		}
		names := ""
		for _, name := range []string{"甲", "乙", "丙"} {
			names += strings.Repeat(name, strings.Count(tg.Texts(), "角色 "+name))
		}
		if names != want {
			t.Errorf("提醒了 %q，期望 %q", names, want)
		}
		return next
	}

	// 第一个角色没满，第二个满了也要提醒；第三个查询失败不影响其他角色
	if next := check("乙"); next < 2*time.Hour || next > 4*time.Hour {
		t.Errorf("下次检查时间 %v", next)
	}
	check("") // 不重复提醒
	ap["1"], ap["2"] = 80, 10
	check("甲") // 乙的理智用掉了
	ap["2"] = 85
	check("乙") // 再次达到时重新提醒，不用等到第二天

	ap = nil
	if next := check(""); next != retryDelay {
		t.Errorf("全部失败应在 %v 后重试，实际 %v", retryDelay, next)
	}
	enabled = false
	if _, ok := s.checkUser(7); ok {
		t.Error("关闭提醒后应停止检查")
	}
}

func TestUntilTarget(t *testing.T) {
	// 差 2 点，当前这点已恢复 100 秒
	if got := untilTarget(78, 80, 1000, 1100); got != (2*360-100+30)*time.Second {
		t.Error(got)
	}
	if got := untilTarget(79, 80, 1000, 1000+360*5+10); got != (360-10+30)*time.Second {
		t.Error(got)
	}
}
