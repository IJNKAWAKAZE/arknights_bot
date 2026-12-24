package system

import (
	"arknights_bot/config"
	"time"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// PingHandle 存活测试：回一个贴纸，命令和贴纸过一会儿都会删掉
func PingHandle(c *tgbotapi.Context) error {
	c.DeleteAfter(5 * time.Second)
	sticker := tgbotapi.NewSticker(c.ChatID(), tgbotapi.FileID(config.Get().Sticker.Ping))
	sticker.ReplyToMessageID = c.Message.MessageID
	msg, err := c.Bot.Send(sticker)
	if err != nil {
		return err
	}
	c.Bot.DeleteLater(c.ChatID(), msg.MessageID, config.Get().MsgDelDelay)
	return nil
}
