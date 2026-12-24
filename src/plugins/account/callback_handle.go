package account

import (
	"arknights_bot/plugins/skland"
	"arknights_bot/utils/model"
	"arknights_bot/utils/repo"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"sync"
)

// bindSession 是登录成功后等待用户选择角色的状态。
// 回调数据里只放 uid，避免中文昵称让 callback_data 超过 Telegram 的 64 字节限制。
type bindSession struct {
	sklandId string
	players  map[string]skland.Player
}

var (
	bindMu       sync.Mutex
	bindSessions = make(map[int64]bindSession)
)

func setBindSession(chatId int64, sklandId string, players []*skland.Player) {
	m := make(map[string]skland.Player, len(players))
	for _, p := range players {
		if p != nil {
			m[p.Uid] = *p
		}
	}
	bindMu.Lock()
	bindSessions[chatId] = bindSession{sklandId: sklandId, players: m}
	bindMu.Unlock()
}

func getBindCandidate(chatId int64, uid string) (player skland.Player, sklandId string, ok bool) {
	bindMu.Lock()
	defer bindMu.Unlock()
	session := bindSessions[chatId]
	player, ok = session.players[uid]
	return player, session.sklandId, ok
}

const tokenGuide = "🔑 *如何获取 Token*\n\n" +
	"🌏 *国服*\n" +
	"1️⃣ 前往森空岛登录\n" +
	"2️⃣ 打开下方「获取国服 Token」按钮\n" +
	"3️⃣ 复制 `content` 中的 token\n\n" +
	"🌍 *国际服*\n" +
	"1️⃣ 前往森空港登录\n" +
	"2️⃣ 打开下方「获取国际服 Token」按钮\n" +
	"3️⃣ 复制 `content` 中的 token\n\n" +
	"请直接发送 token，或使用 `/cancel` 取消"

// ChooseServer 选择服务器后，告诉用户怎么拿 token，并等待用户把 token 发过来。
// 回调数据：chooseServer,<服务器>,<setToken 或 resetToken>
func ChooseServer(c *tgbotapi.Context) error {
	serverName, waitKey := c.Arg(0), c.Arg(1)
	if waitKey != WaitSetToken && waitKey != WaitResetToken {
		return nil
	}
	kb := tgbotapi.NewKeyboard().
		Row(tgbotapi.URLBtn("🌏 森空岛登录", "https://www.skland.com"), tgbotapi.URLBtn("🔑 获取国服 Token", "https://web-api.skland.com/account/info/hg")).
		Row(tgbotapi.URLBtn("🌍 森空港登录", "https://www.skport.com"), tgbotapi.URLBtn("🔑 获取国际服 Token", "https://web-api.skport.com/cookie_store/account_token"))
	c.Wait(waitKey, serverName)
	// 先用富消息发：两个服务器的步骤各自折叠，只展开用户选的那个。Telegram 不接受时发原来的说明。
	if _, err := c.SendRich(richTokenGuide(serverName), nil, tgbotapi.WithKeyboard(kb)); tgbotapi.IsBadRequest(err) {
		c.Send(tokenGuide, tgbotapi.WithKeyboard(kb), tgbotapi.WithMarkdownV2())
	}
	return c.Delete()
}

// richTokenGuide 生成获取 token 的说明，serverName 是用户选的服务器（国服 或 国际服）
func richTokenGuide(serverName string) string {
	steps := func(server, site string) string {
		open := ""
		if server == serverName {
			open = " open"
		}
		return "<details" + open + "><summary>" + server + "</summary><ol>" +
			"<li>前往" + site + "登录</li>" +
			"<li>打开下方「获取" + server + " Token」按钮</li>" +
			"<li>复制 <code>content</code> 中的 token</li>" +
			"</ol></details>"
	}
	return "<h3>🔑 如何获取 Token</h3>" +
		steps("国服", "森空岛") +
		steps("国际服", "森空港") +
		"<p>请直接发送 token，或使用 /cancel 取消</p>"
}

// ChoosePlayer 选择绑定角色。回调数据：bind,<uid>
func ChoosePlayer(c *tgbotapi.Context) error {
	uid := c.Arg(0)
	if uid == "" {
		return nil
	}
	userId, chatId := c.UserID(), c.ChatID()

	const expired = "角色选择已过期，请重新使用 /bind 绑定。"
	candidate, sklandId, ok := getBindCandidate(chatId, uid)
	if !ok {
		_, err := c.Send(expired)
		return err
	}
	userAccount, found, err := repo.GetAccountBySklandId(userId, sklandId)
	if err := repo.Check(err, chatId); err != nil {
		return err
	}
	if !found {
		_, err := c.Send(expired)
		return err
	}

	userPlayer, bound, err := repo.GetPlayerByUserId(userId, uid)
	if err := repo.Check(err, chatId); err != nil {
		return err
	}
	if bound {
		// 角色可能换绑到了另一个森空岛账号，账号也要一起更新
		userPlayer.AccountId = userAccount.Id
		userPlayer.PlayerName = candidate.NickName
		userPlayer.ServerName = candidate.ChannelName
		if err := repo.Check(repo.SavePlayer(&userPlayer), chatId); err != nil {
			return err
		}
		_, err := c.Send("此角色已绑定，更新角色信息。")
		return err
	}

	userPlayer = model.UserPlayer{
		AccountId:  userAccount.Id,
		UserName:   userAccount.UserName,
		UserNumber: userAccount.UserNumber,
		Uid:        uid,
		ServerName: candidate.ChannelName,
		PlayerName: candidate.NickName,
	}
	if err := repo.Check(repo.CreatePlayer(&userPlayer), chatId); err != nil {
		return err
	}
	_, err = c.Send("角色绑定成功！")
	return err
}

// UnbindPlayer 解绑角色。回调数据：unbind,<uid>
func UnbindPlayer(c *tgbotapi.Context) error {
	uid := c.Arg(0)
	if uid == "" {
		return nil
	}
	removedAll, err := repo.UnbindPlayer(c.UserID(), uid)
	if err != nil {
		c.Send("角色解绑失败，请稍后重试。")
		return err
	}
	text := "角色解绑成功！"
	if removedAll {
		text += "\n已没有绑定的角色，保存的登录凭据已一并删除。"
	}
	c.Send(text)
	return c.Delete()
}
