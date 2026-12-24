package system

import (
	"arknights_bot/config"
	"time"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// PingHandle 存活测试：回一个贴纸，命令和贴纸过一会儿都会删掉
func PingHandle(c *tgbotapi.Context) error {
	chatId := c.ChatID()
	sticker := tgbotapi.NewSticker(chatId, tgbotapi.FileID(config.Get().Sticker.Ping))
	sticker.ReplyToMessageID = c.Message.MessageID
	msg, err := c.Bot.Send(sticker)
	config.Arknights.DeleteLater(chatId, c.Message.MessageID, 5*time.Second)
	if err != nil {
		return err
	}
	config.Arknights.DeleteLater(chatId, msg.MessageID, config.Get().MsgDelDelay)
	return nil
}
