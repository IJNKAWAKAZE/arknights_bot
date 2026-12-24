package config

import (
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"github.com/spf13/viper"
	"log"
	"net/http"
	"time"
)

var Arknights *tgbotapi.Bot

func Bot() error {
	token := viper.GetString("bot.token")
	bot, err := tgbotapi.NewBotAPIWithClient(token, tgbotapi.APIEndpoint, &http.Client{Timeout: 75 * time.Second})
	if err != nil {
		log.Println(err)
		return err
	}
	Arknights = bot.AddHandle()
	Arknights.OwnerID = viper.GetInt64("bot.owner")
	// 延迟删除的任务存进 Redis，重启后不会丢
	Arknights.DeleteStore = redisDeleteStore{}
	// 保留升级 SDK 前的命令日志（新版 SDK 默认关闭）
	Arknights.LogCommands = true
	Arknights.OnError = func(c *tgbotapi.Context, err error) {
		log.Println("Plugin Error", err)
	}
	log.Println("机器人初始化完成")
	return nil
}
