package system

import (
	"arknights_bot/config"
	"arknights_bot/plugins/notice"
	"arknights_bot/utils/cache"
	"arknights_bot/utils/render"
	"fmt"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"log"
	"time"
)

// HeadhuntHandle 寻访模拟
func HeadhuntHandle(c *tgbotapi.Context) error {
	chatId := c.ChatID()
	userId := c.UserID()
	messageId := c.Message.MessageID
	param := c.Message.CommandArguments()
	headhuntKey := fmt.Sprintf("headhuntFlag:%d", chatId)
	tip := func(text string) error {
		return notice.Send(c, notice.Notice{Text: text, NoReply: true, AutoClean: true})
	}

	if param != "" {
		if !config.Arknights.IsAdmin(chatId, userId) {
			return tip("无使用权限！")
		}
		switch param {
		case "on":
			cache.RedisSet(headhuntKey, "on", 0)
			return tip("模拟寻访已开启！")
		case "off":
			cache.RedisSet(headhuntKey, "off", 0)
			return tip("模拟寻访已关闭！")
		}
		return tip("参数错误，请使用 on 或 off。")
	}
	if cache.RedisGet(headhuntKey) == "off" {
		return tip("模拟寻访功能已关闭！")
	}

	key := fmt.Sprintf("headhuntTimes:%d", userId)
	inGroup := !c.Message.Chat.IsPrivate()
	if inGroup {
		// 用原子自增代替“读-改-写”，避免同一用户在不同会话并发时丢失计数或突破每日上限。
		if cache.RedisIncr(key) > int64(config.Get().Headhunt.Times) {
			cache.RedisDecr(key)
			config.Arknights.DeleteLater(chatId, messageId, time.Minute)
			msg, err := config.Arknights.ReplyText(chatId, messageId, "已达到每日次数限制！")
			if err != nil {
				return err
			}
			config.Arknights.DeleteLater(chatId, msg.MessageID, time.Minute)
			return nil
		}
	}

	_, _ = config.Arknights.SendChatAction(chatId, "upload_photo")
	pic, err := render.Image("Headhunt.tmpl", headhunt(userId), render.Options{Scale: 1})
	if err != nil {
		log.Println("生成寻访图片失败:", err)
		if inGroup {
			cache.RedisDecr(key)
		}
		msg, err := config.Arknights.ReplyText(chatId, messageId, renderFailed)
		if err != nil {
			return err
		}
		config.Arknights.DeleteLater(chatId, msg.MessageID, 5*time.Second)
		return nil
	}
	sendPhoto := tgbotapi.NewPhoto(chatId, tgbotapi.FileBytes{Bytes: pic})
	sendPhoto.ReplyToMessageID = messageId
	msg, err := config.Arknights.Send(sendPhoto)
	if err != nil {
		return err
	}
	if !c.Message.Chat.IsPrivate() {
		config.Arknights.DeleteLater(chatId, msg.MessageID, 10*time.Minute)
		config.Arknights.DeleteLater(chatId, messageId, 10*time.Minute)
	}
	return nil
}
func ResetHeadhuntTimes() {
	res, ctx := cache.RedisScanKeys("headhuntTimes:*")
	for res.Next(ctx) {
		cache.RedisDel(res.Val())
	}
}
