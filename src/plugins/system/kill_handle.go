package system

import (
	"arknights_bot/core/shutdown"
	"arknights_bot/plugins/notice"
	"log"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// KillHandle 关闭机器人，仅拥有者可用
func KillHandle(c *tgbotapi.Context) error {
	notice.CleanCommand(c)
	log.Println("关闭机器人")
	go shutdown.All()
	return nil
}
