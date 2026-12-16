package system

import (
	"arknights_bot/config"
	"arknights_bot/plugins/messagecleaner"
	"arknights_bot/plugins/notice"
	"arknights_bot/utils/model"
	"arknights_bot/utils/repo"
	"fmt"
	"strconv"
	"strings"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// 以下命令只有群管理员能使用，权限在注册时由 AdminOnly 检查

// NewsHandle 动态推送开关
var NewsHandle = toggle(repo.GroupNews, "动态推送已", func(g model.GroupJoined) int64 { return g.News })

// BirthdayHandle 生日推送开关
var BirthdayHandle = toggle(repo.GroupBirthday, "生日推送已", func(g model.GroupJoined) int64 { return g.Birthday })

// RequestModeHandle 入群申请验证开关
var RequestModeHandle = toggle(repo.GroupRequestMode, "请求模式", func(g model.GroupJoined) int64 { return g.RequestMode })

// toggle 生成一个开关命令：每次执行切换一次状态
func toggle(setting, name string, current func(model.GroupJoined) int64) tgbotapi.HandlerFunc {
	return func(c *tgbotapi.Context) error {
		notice.CleanCommand(c)
		group, err := repo.GetGroup(c.ChatID())
		if err := repo.Check(err, c.ChatID()); err != nil {
			return err
		}
		value, text := int64(1), name+"开启！"
		if current(group) == 1 {
			value, text = 0, name+"关闭！"
		}
		if err := repo.Check(repo.SetGroup(c.Message.Chat, setting, value), c.ChatID()); err != nil {
			return err
		}
		return notice.Brief(c, text)
	}
}

// WelcomeHandle 设置入群欢迎信息
func WelcomeHandle(c *tgbotapi.Context) error {
	notice.CleanCommand(c)
	text := c.Message.CommandArguments()
	if text == "" {
		return notice.Brief(c, "请在命令后面输入欢迎信息！")
	}
	if err := repo.Check(repo.SetGroup(c.Message.Chat, repo.GroupWelcome, text), c.ChatID()); err != nil {
		return err
	}
	return notice.Brief(c, "设置入群欢迎信息成功")
}

// RegulationHandle 把回复的消息设为群规
func RegulationHandle(c *tgbotapi.Context) error {
	notice.CleanCommand(c)
	target := c.Message.ReplyToMessage
	if target == nil {
		return notice.Brief(c, "请回复要设为群规的消息！")
	}
	if err := repo.Check(repo.SetGroup(c.Message.Chat, repo.GroupRegulation, target.MessageID), c.ChatID()); err != nil {
		return err
	}
	msg, err := config.Arknights.SendMarkdownV2(c.ChatID(), fmt.Sprintf("消息%s已设置为群规！", messageLink(target)))
	if err != nil {
		return err
	}
	messagecleaner.AddDelQueue(c.ChatID(), msg.MessageID, config.MsgDelDelay)
	return nil
}

// messageLink 生成指向消息的 MarkdownV2 链接
func messageLink(m *tgbotapi.Message) string {
	chat := "c/" + strings.TrimPrefix(strconv.FormatInt(m.Chat.ID, 10), "-100")
	if m.Chat.UserName != "" {
		chat = m.Chat.UserName
	}
	return fmt.Sprintf("[%d](https://t.me/%s/%d)", m.MessageID, chat, m.MessageID)
}
