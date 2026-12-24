package config

import (
	"testing"
	"time"
)

// 用示例配置文件检查每一类配置都能读到，字段名写错时这里会发现
func TestLoadExampleConfig(t *testing.T) {
	if err := LoadConfig("../../arknights.example.yaml"); err != nil {
		t.Fatal(err)
	}
	cfg := Get()
	checks := map[string]bool{
		"bot.name":                     cfg.Bot.Name == "PtiIopsis_bot",
		"bot.msg_del_delay":            cfg.MsgDelDelay == 10*time.Second,
		"sticker.ping":                 cfg.Sticker.Ping != "",
		"api.user_agent":               cfg.API.UserAgent != "",
		"api.wiki":                     cfg.API.Wiki == "https://prts.wiki/w/",
		"api.voice_data":               cfg.API.VoiceData != "",
		"api.enemy":                    cfg.API.Enemy != "",
		"api.bilibili_buvid":           cfg.API.BilibiliBuvid != "",
		"api.bilibili_register_buvid":  cfg.API.BilibiliRegisterBuvid != "",
		"api.bilibili_dynamic":         cfg.API.BilibiliDynamic != "",
		"api.telegraph":                cfg.API.Telegraph != "",
		"api.skin_table":               cfg.API.SkinTable != "",
		"api.nation_table":             cfg.API.NationTable != "",
		"api.item_table":               cfg.API.ItemTable != "",
		"api.calendar":                 cfg.API.Calendar != "",
		"mysql.dsn":                    cfg.MySQL.DSN != "",
		"redis.addr":                   cfg.Redis.Addr == "localhost:6379",
		"redis.pwd":                    cfg.Redis.Pwd == "123456",
		"redis.pool_size":              cfg.Redis.PoolSize == 20,
		"http.host":                    cfg.HTTP.Host == "127.0.0.1",
		"http.port":                    cfg.HTTP.Port == "23333",
		"screenshot.image_timeout":     cfg.Screenshot.ImageTimeout == 10,
		"screenshot.image_grace":       cfg.Screenshot.ImageGrace == 6,
		"local_assets.dir":             cfg.LocalAssets.Dir == "./assets_local",
		"local_assets.remote_fallback": cfg.LocalAssets.RemoteFallback,
		"local_assets.concurrency":     cfg.LocalAssets.Concurrency == 4,
		"local_assets.retry":           cfg.LocalAssets.Retry == 3,
		"telegraph.token":              cfg.Telegraph.Token != "",
		"headhunt.times":               cfg.Headhunt.Times == 3,
		"headhunt.up_weight":           cfg.Headhunt.UpWeight == 70,
		"headhunt.pool_up_6":           cfg.PoolUP[6] == "黍/左乐" && cfg.PoolUP[7] == "empty" && cfg.PoolUP[5] == "小满",
		"headhunt.pool_3":              cfg.Pool[3] != "" && cfg.Pool[6] != "",
		"recruit.missing.jp":           cfg.RecruitMissing["凯尔希"] != "",
		"recruit.tags":                 cfg.RecruitTagMap["资深千员"] == "资深",
		"enemy_name":                   cfg.EnemyName["W"] == "W(敌方)",
		"ignore_birthday":              cfg.IgnoreBirthday["烛煌"] != "",
		"ad":                           len(cfg.ADWords) == 4,
		"proxy":                        cfg.Proxy == "http://localhost:1234",
	}
	for key, ok := range checks {
		if !ok {
			t.Errorf("%s 没有正确读取", key)
		}
	}
}
