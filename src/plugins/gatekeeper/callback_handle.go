package gatekeeper

import (
	"strconv"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// CallBackData 处理群内验证题目下的按钮。
// 回调数据：verify,<被验证的用户>,<选项或 PASS/BAN>,<入群提醒的消息 ID>
func CallBackData(c *tgbotapi.Context) error {
	if len(c.Args()) < 3 {
		return nil
	}
	userId, _ := strconv.ParseInt(c.Arg(0), 10, 64)
	choice := c.Arg(1)
	joinMessageId, _ := strconv.ParseInt(c.Arg(2), 10, 64)
	chatId := c.ChatID()
	clicker := c.CallbackQuery.From

	// 管理员手动放行或封禁
	if choice == "PASS" || choice == "BAN" {
		if !c.Bot.IsAdminWithPermissions(chatId, clicker.ID, tgbotapi.AdminCanRestrictMembers) {
			return c.Alert("无使用权限！")
		}
		p, ok := verifySet.take(chatId, userId)
		if !ok {
			return c.Answer("")
		}
		if choice == "PASS" {
			auditJoin(chatId, userId, p.Name, "管理员放行", "管理员手动放行，操作人："+clicker.FullName())
			c.Answer("")
			return pass(c, chatId, userId)
		}
		auditJoin(chatId, userId, p.Name, "封禁", "管理员手动封禁，操作人："+clicker.FullName())
		c.Bot.BanChatMember(chatId, userId)
		c.Delete()
		deleteMessage(chatId, joinMessageId)
		return c.Answer("")
	}

	// 新成员自己答题
	if userId != clicker.ID {
		return c.Alert("这不是你的验证！")
	}
	p, result, ok := verifySet.click(chatId, userId, choice)
	if !ok {
		return nil
	}
	switch result {
	case clickIgnored:
		return c.Answer("")
	case clickProgress, clickWrong:
		tip := ""
		if result == clickWrong {
			tip = "点错了，请从第 1 位干员重新开始。"
		}
		c.Answer(tip)
		buttons := memberButtons(p.Challenge, userId, joinMessageId)
		return c.Edit(promptText(memberIntro(p.Name, userId), p.Challenge, p.TextOnly),
			tgbotapi.WithMarkdownV2(), tgbotapi.WithKeyboard(tgbotapi.NewInlineKeyboardMarkup(buttons...)))
	case clickFailed:
		c.Alert("验证未通过，请一分钟后再试！")
		auditJoin(chatId, userId, clicker.FullName(), "拒绝", "人工模式验证答错")
		kick(chatId, userId)
		c.Delete()
		deleteMessage(chatId, joinMessageId)
		return nil
	}
	c.Alert("验证通过！")
	auditJoin(chatId, userId, clicker.FullName(), "验证通过", "人工模式验证答对")
	if err := pass(c, chatId, userId); err != nil {
		return err
	}
	return sendWelcome(c.CallbackQuery.Message.Chat, clicker)
}

// pass 恢复发言权限并删除题目
func pass(c *tgbotapi.Context, chatId, userId int64) error {
	_, err := c.Bot.UnrestrictMember(chatId, userId)
	c.Delete()
	return err
}
