package gatekeeper

import (
	"arknights_bot/config"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"strconv"
	"strings"
)

func CallBackData(c *tgbotapi.Context) error {
	callBack := c.Update
	callbackQuery := callBack.CallbackQuery
	data := callBack.CallbackData()
	d := strings.Split(data, ",")

	if len(d) < 4 {
		return nil
	}

	userId, _ := strconv.ParseInt(d[1], 10, 64)
	chatId := callbackQuery.Message.Chat.ID
	joinMessageId, _ := strconv.ParseInt(d[3], 10, 64)

	if d[2] == "PASS" || d[2] == "BAN" {

		if !config.Arknights.IsAdminWithPermissions(chatId, callbackQuery.From.ID, tgbotapi.AdminCanRestrictMembers) {
			c.Alert("无使用权限！")
			return nil
		}
		if p, ok := verifySet.take(chatId, userId); ok {
			if d[2] == "PASS" {
				auditJoin(chatId, userId, p.Name, "管理员放行", "管理员手动放行，操作人："+callbackQuery.From.FullName())
				c.Answer("")
				return pass(c, chatId, userId)
			}

			if d[2] == "BAN" {
				auditJoin(chatId, userId, p.Name, "封禁", "管理员手动封禁，操作人："+callbackQuery.From.FullName())
				config.Arknights.BanChatMember(chatId, userId)
				c.Delete()
				deleteMessage(chatId, joinMessageId)
			}
		}

		c.Answer("")
		return nil
	}

	if userId != callbackQuery.From.ID {
		c.Alert("这不是你的验证！")
		return nil
	}
	if p, ok := verifySet.take(chatId, userId); ok {
		if d[2] != p.Answer {
			c.Alert("验证未通过，请一分钟后再试！")
			auditJoin(chatId, userId, callbackQuery.From.FullName(), "拒绝", "人工模式验证答错")
			kick(chatId, userId)
			c.Delete()
			deleteMessage(chatId, joinMessageId)
			return nil
		}

		c.Alert("验证通过！")
		auditJoin(chatId, userId, callbackQuery.From.FullName(), "验证通过", "人工模式验证答对")
		if err := pass(c, chatId, userId); err != nil {
			return err
		}
		return sendWelcome(callbackQuery.Message.Chat, callbackQuery.From)
	}
	return nil
}

// pass 恢复发言权限并删除题目
func pass(c *tgbotapi.Context, chatId, userId int64) error {
	_, err := config.Arknights.UnrestrictMember(chatId, userId)
	c.Delete()
	return err
}
