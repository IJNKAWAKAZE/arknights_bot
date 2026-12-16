package account

import (
	"arknights_bot/config"
	"arknights_bot/plugins/skland"
	"arknights_bot/utils/repo"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	gonanoid "github.com/matoous/go-nanoid/v2"
	"strings"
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

// ChooseServer 选择服务器
func ChooseServer(callBack tgbotapi.Update) error {
	callbackQuery := callBack.CallbackQuery
	callbackQuery.Answer(false, "")
	data := callBack.CallbackData()
	d := strings.Split(data, ",")

	if len(d) < 3 {
		return nil
	}

	chatId := callbackQuery.Message.Chat.ID
	userId := callbackQuery.From.ID
	serverName, operType := d[1], d[2]
	if operType != WaitSetToken && operType != WaitResetToken {
		return nil
	}

	sendMessage := tgbotapi.NewMessage(chatId,
		"🔑 *如何获取 Token*\n\n"+
			"🌏 *国服*\n"+
			"1️⃣ 前往森空岛登录\n"+
			"2️⃣ 打开下方「获取国服 Token」按钮\n"+
			"3️⃣ 复制 `content` 中的 token\n\n"+
			"🌍 *国际服*\n"+
			"1️⃣ 前往森空港登录\n"+
			"2️⃣ 打开下方「获取国际服 Token」按钮\n"+
			"3️⃣ 复制 `content` 中的 token\n\n"+
			"请直接发送 token，或使用 `/cancel` 取消",
	)
	sendMessage.ParseMode = tgbotapi.ModeMarkdownV2
	kb, err := tgbotapi.NewKeyboard().
		Row(tgbotapi.URLBtn("🌏 森空岛登录", "https://www.skland.com"), tgbotapi.URLBtn("🔑 获取国服 Token", "https://web-api.skland.com/account/info/hg")).
		Row(tgbotapi.URLBtn("🌍 森空港登录", "https://www.skport.com"), tgbotapi.URLBtn("🔑 获取国际服 Token", "https://web-api.skport.com/cookie_store/account_token")).
		Build()
	if err != nil {
		return err
	}
	sendMessage.ReplyMarkup = kb
	config.Arknights.SetWaitMessage(userId, operType, serverName)
	config.Arknights.Send(sendMessage)
	callbackQuery.Message.Delete()
	return nil
}

// ChoosePlayer 选择绑定角色
func ChoosePlayer(callBack tgbotapi.Update) error {
	callbackQuery := callBack.CallbackQuery
	callbackQuery.Answer(false, "")
	data := callBack.CallbackData()
	d := strings.Split(data, ",")

	if len(d) < 2 {
		return nil
	}

	userId := callbackQuery.From.ID
	chatId := callbackQuery.Message.Chat.ID

	uid := d[1]
	const expired = "角色选择已过期，请重新使用 /bind 绑定。"
	candidate, sklandId, ok := getBindCandidate(chatId, uid)
	if !ok {
		config.Arknights.SendText(chatId, expired)
		return nil
	}

	var userAccount UserAccount
	var userPlayer UserPlayer
	if err := repo.CheckDB(repo.GetAccountByUserIdAndSklandId(userId, sklandId).Scan(&userAccount), chatId); err != nil {
		return err
	}
	if userAccount.Id == "" {
		config.Arknights.SendText(chatId, expired)
		return nil
	}
	res := repo.GetPlayerByUserId(userId, uid).Scan(&userPlayer)
	if err := repo.CheckDB(res, chatId); err != nil {
		return err
	}
	if res.RowsAffected == 0 {
		id, _ := gonanoid.New(32)
		userPlayer = UserPlayer{
			Id:         id,
			AccountId:  userAccount.Id,
			UserName:   userAccount.UserName,
			UserNumber: userAccount.UserNumber,
			Uid:        uid,
			ServerName: candidate.ChannelName,
			PlayerName: candidate.NickName,
		}
		if err := repo.CheckDB(config.DBEngine.Table("user_player").Create(&userPlayer), chatId); err != nil {
			return err
		}
	} else {
		// 角色可能换绑到了另一个森空岛账号，账号也要一起更新
		userPlayer.AccountId = userAccount.Id
		userPlayer.PlayerName = candidate.NickName
		userPlayer.ServerName = candidate.ChannelName
		if err := repo.CheckDB(config.DBEngine.Table("user_player").Save(&userPlayer), chatId); err != nil {
			return err
		}
		config.Arknights.SendText(chatId, "此角色已绑定，更新角色信息。")
		return nil
	}
	config.Arknights.SendText(chatId, "角色绑定成功！")
	return nil
}

// UnbindPlayer 解绑角色
func UnbindPlayer(callBack tgbotapi.Update) error {
	callbackQuery := callBack.CallbackQuery
	callbackQuery.Answer(false, "")
	data := callBack.CallbackData()
	d := strings.Split(data, ",")

	if len(d) < 2 {
		return nil
	}

	userId := callbackQuery.From.ID
	chatId := callbackQuery.Message.Chat.ID

	removedAll, err := repo.UnbindPlayer(userId, d[1])
	if err != nil {
		config.Arknights.SendText(chatId, "角色解绑失败，请稍后重试。")
		return err
	}
	text := "角色解绑成功！"
	if removedAll {
		text += "\n已没有绑定的角色，保存的登录凭据已一并删除。"
	}
	config.Arknights.SendText(chatId, text)
	callbackQuery.Message.Delete()
	return nil
}
