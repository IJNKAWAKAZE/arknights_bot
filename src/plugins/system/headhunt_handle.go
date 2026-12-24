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
	param := c.Message.CommandArguments()
	headhuntKey := fmt.Sprintf("headhuntFlag:%d", chatId)
	tip := func(text string) error {
		return notice.Send(c, notice.Notice{Text: text, NoReply: true, AutoClean: true})
	}

	if param != "" {
		if !c.Bot.IsAdmin(chatId, userId) {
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
			c.DeleteAfter(time.Minute)
			_, err := c.Reply("已达到每日次数限制！", tgbotapi.DeleteAfter(time.Minute))
			return err
		}
	}

	stop := c.UploadingPhoto()
	defer stop()
	pic, err := render.Image("Headhunt.tmpl", headhunt(userId), render.Options{Scale: 1})
	if err != nil {
		log.Println("生成寻访图片失败:", err)
		if inGroup {
			cache.RedisDecr(key)
		}
		_, err := c.Reply(renderFailed, tgbotapi.DeleteAfter(5*time.Second))
		return err
	}
	if !inGroup {
		_, err = c.ReplyPhoto(tgbotapi.FileBytes{Bytes: pic})
		return err
	}
	// 群里的寻访结果和命令 10 分钟后一起删掉
	c.DeleteAfter(10 * time.Minute)
	_, err = c.ReplyPhoto(tgbotapi.FileBytes{Bytes: pic}, tgbotapi.DeleteAfter(10*time.Minute))
	return err
}

// ResetHeadhuntTimes 每天零点清空寻访次数
func ResetHeadhuntTimes() {
	res, ctx := cache.RedisScanKeys("headhuntTimes:*")
	for res.Next(ctx) {
		cache.RedisDel(res.Val())
	}
}
