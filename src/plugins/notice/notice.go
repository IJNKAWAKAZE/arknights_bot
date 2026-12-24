// Package notice 发送只和命令发起人有关的提示：未绑定、参数错误、选择角色等。
package notice

import (
	"arknights_bot/config"
	"arknights_bot/plugins/messagecleaner"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// Notice 是一条提示
type Notice struct {
	Text      string
	ParseMode string
	Keyboard  *tgbotapi.Keyboard
	NoReply   bool // 不引用用户的命令消息
	AutoClean bool // 在 MsgDelDelay 后删除这条提示
}

// Tip 回复一条纯文本提示
func Tip(c *tgbotapi.Context, text string) error {
	return Send(c, Notice{Text: text})
}

// Brief 回复一条纯文本提示，过一会儿自动删除
func Brief(c *tgbotapi.Context, text string) error {
	return Send(c, Notice{Text: text, AutoClean: true})
}

// CleanCommand 在 5 秒后删除触发命令的消息
func CleanCommand(c *tgbotapi.Context) {
	messagecleaner.AddDelQueue(c.ChatID(), c.Msg().MessageID, 5)
}

// Send 发送提示
func Send(c *tgbotapi.Context, n Notice) error {
	var opts []tgbotapi.SendOption
	if n.ParseMode != "" {
		opts = append(opts, tgbotapi.WithParseMode(n.ParseMode))
	}
	if n.Keyboard != nil {
		opts = append(opts, tgbotapi.WithKeyboard(n.Keyboard))
	}
	if n.NoReply {
		opts = append(opts, tgbotapi.WithoutReply())
	}
	msg, err := c.Reply(n.Text, opts...)
	if err != nil {
		return err
	}
	if n.AutoClean {
		messagecleaner.AddDelQueue(msg.Chat.ID, msg.MessageID, config.MsgDelDelay)
	}
	return nil
}

// ChooseInline 用于命令没带参数的情况：删掉命令，发一个按钮让用户在当前聊天里搜索。
// query 是点击按钮后填进输入框的内联查询前缀，例如 "干员-"。
func ChooseInline(c *tgbotapi.Context, text, button, query string) error {
	_ = c.Delete()
	kb := tgbotapi.NewKeyboard().Row(tgbotapi.RawBtn(tgbotapi.InlineKeyboardButton{
		Text:                         button,
		SwitchInlineQueryCurrentChat: &query,
	}))
	return Send(c, Notice{Text: text, Keyboard: kb, NoReply: true, AutoClean: true})
}
