package player

import (
	"arknights_bot/config"
	"arknights_bot/plugins/account"
	"arknights_bot/plugins/messagecleaner"
	"arknights_bot/utils/repo"
	"fmt"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"log"
	"runtime/debug"
)

// command 描述一个玩家命令。框架负责查询绑定、检查参数和选择角色，run 只处理选定的角色。
type command struct {
	prompt string                   // 绑定多个角色时的选择提示，默认"请选择要查询的角色"
	cnOnly bool                     // 国际服暂不可用
	check  func(args string) string // 检查参数，返回要提示的文字，为空表示通过
	run    func(q *query) error
}

// query 是一次具体的查询：在 Context（触发命令的消息）的基础上，带上选定的角色。
// 因此 q.Reply 等方法回复的始终是用户发出的命令，而不是选择角色的按钮消息。
type query struct {
	*tgbotapi.Context
	Args    string
	UID     string
	Account account.UserAccount
}

// handle 是注册到机器人的处理函数
func (cmd command) handle(c *tgbotapi.Context) error {
	_, players, ok, err := account.Bound(c)
	if err != nil || !ok {
		return err
	}
	if cmd.check != nil {
		if tip := cmd.check(c.Message.CommandArguments()); tip != "" {
			_, err := c.Reply(tip)
			return err
		}
	}
	if len(players) > 1 {
		return cmd.choosePlayer(c, players)
	}
	return cmd.runFor(c, players[0].Uid)
}

// choosePlayer 让用户选择角色，按钮只允许发起命令的用户点击
func (cmd command) choosePlayer(c *tgbotapi.Context, players []account.UserPlayer) error {
	id := pending.add(func(uid string) error { return cmd.runFor(c, uid) })
	kb := tgbotapi.NewKeyboard()
	for _, p := range players {
		kb.Row(tgbotapi.Btn(fmt.Sprintf("%s(%s)", p.PlayerName, p.ServerName), "player", id, p.Uid).For(c.UserID()))
	}
	prompt := cmd.prompt
	if prompt == "" {
		prompt = "请选择要查询的角色"
	}
	msg, err := c.Send(prompt, tgbotapi.WithKeyboard(kb))
	if err != nil {
		return err
	}
	messagecleaner.AddDelQueue(msg.Chat.ID, msg.MessageID, config.MsgDelDelay)
	return nil
}

// SelectPlayer 处理选择角色的按钮
func SelectPlayer(c *tgbotapi.Context) error {
	run, ok := pending.take(c.Arg(0))
	if !ok {
		return c.Alert("选择已失效，请重新发送命令。")
	}
	if err := c.Answer("正在处理，请勿重复点击"); err != nil {
		log.Println("应答按钮失败:", err)
	}
	return run(c.Arg(1))
}

// runFor 对选定的角色执行命令
func (cmd command) runFor(c *tgbotapi.Context, uid string) (err error) {
	defer func() {
		// 接口数据异常时至少给用户一个提示，而不是没有任何反应
		if r := recover(); r != nil {
			log.Printf("处理玩家命令异常: %v\n%s", r, debug.Stack())
			_, err = c.Reply("处理失败，请稍后重试。")
		}
	}()
	q := &query{Context: c, Args: c.Message.CommandArguments(), UID: uid}
	res := repo.GetAccountByUid(c.UserID(), uid).Scan(&q.Account)
	if err := repo.CheckDB(res, c.ChatID()); err != nil {
		return err
	}
	if res.RowsAffected == 0 {
		_, err := c.Reply("未找到该角色，可能已经解绑。")
		return err
	}
	if cmd.cnOnly && q.Account.ServerName == "国际服" {
		_, err := c.Reply("国际服暂不可用")
		return err
	}
	return cmd.run(q)
}
