package system

import (
	"arknights_bot/config"
	"arknights_bot/utils/render"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"log"
	"sync"
)

// fileId 缓存帮助图片，改并发执行后需要加锁保护。
var (
	fileId   string
	fileIdMu sync.Mutex
)

// renderFailed 出图失败时的提示，具体原因只写日志
const renderFailed = "图片生成失败，请稍后重试。"

// HelpHandle 帮助
func HelpHandle(c *tgbotapi.Context) error {
	update := c.Update
	chatId := update.Message.Chat.ID
	messageId := update.Message.MessageID

	_, _ = config.Arknights.SendChatAction(chatId, "upload_photo")

	fileIdMu.Lock()
	if fileId == "" {
		pic, err := render.Image("Help.tmpl", helpPage(), render.Options{Scale: 1.5})
		if err != nil {
			fileIdMu.Unlock()
			log.Println("生成帮助图片失败:", err)
			config.Arknights.ReplyText(chatId, messageId, renderFailed)
			return nil
		}
		sendPhoto := tgbotapi.NewPhoto(chatId, tgbotapi.FileBytes{Bytes: pic})
		sendPhoto.ReplyToMessageID = messageId
		msg, err := config.Arknights.Send(sendPhoto)
		if err != nil {
			fileIdMu.Unlock()
			log.Println(err)
			return err
		}
		fileId = msg.Photo[0].FileID
		fileIdMu.Unlock()
		return nil
	}
	cachedFileId := fileId
	fileIdMu.Unlock()

	sendPhoto := tgbotapi.NewPhoto(chatId, tgbotapi.FileID(cachedFileId))
	sendPhoto.ReplyToMessageID = messageId
	config.Arknights.Send(sendPhoto)
	return nil
}
