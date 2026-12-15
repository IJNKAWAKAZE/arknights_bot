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

// 指令并发执行后，这两个 map 会被多个 goroutine 访问，需要加锁保护。
var (
	accountMapMu  sync.Mutex
	sklandIdMap   = make(map[int64]string)
	serverNameMap = make(map[int64]string)
	// bindCandidates 保存每个聊天当前可选的绑定角色（uid → 角色），
	// 回调数据里只放 uid，避免中文昵称让 callback_data 超过 Telegram 的 64 字节限制。
	bindCandidates = make(map[int64]map[string]skland.Player)
)

func setBindCandidates(chatId int64, players []*skland.Player) {
	m := make(map[string]skland.Player, len(players))
	for _, p := range players {
		if p != nil {
			m[p.Uid] = *p
		}
	}
	accountMapMu.Lock()
	bindCandidates[chatId] = m
	accountMapMu.Unlock()
}

func getBindCandidate(chatId int64, uid string) (skland.Player, bool) {
	accountMapMu.Lock()
	defer accountMapMu.Unlock()
	p, ok := bindCandidates[chatId][uid]
	return p, ok
}

func setServerName(chatId int64, name string) {
	accountMapMu.Lock()
	serverNameMap[chatId] = name
	accountMapMu.Unlock()
}
func getServerName(chatId int64) string {
	accountMapMu.Lock()
	defer accountMapMu.Unlock()
	return serverNameMap[chatId]
}
func setSklandId(chatId int64, id string) {
	accountMapMu.Lock()
	sklandIdMap[chatId] = id
	accountMapMu.Unlock()
}
func getSklandId(chatId int64) string {
	accountMapMu.Lock()
	defer accountMapMu.Unlock()
	return sklandIdMap[chatId]
}
func delSklandId(chatId int64) {
	accountMapMu.Lock()
	delete(sklandIdMap, chatId)
	delete(bindCandidates, chatId)
	accountMapMu.Unlock()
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
	setServerName(chatId, d[1])
	operType := d[2]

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
	config.Arknights.SetWaitMessage(userId, operType)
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
	var serverName, playerName string
	if len(d) >= 4 {
		// 旧格式（升级前发出的按钮）：bind,<uid>,<渠道>,<昵称>
		serverName, playerName = d[2], d[3]
	} else if candidate, ok := getBindCandidate(chatId, uid); ok {
		serverName, playerName = candidate.ChannelName, candidate.NickName
	} else {
		config.Arknights.SendText(chatId, "角色选择已过期，请重新使用 /bind 绑定。")
		return nil
	}
	sklandId := getSklandId(chatId)

	var userAccount UserAccount
	var userPlayer UserPlayer
	if err := repo.CheckDB(repo.GetAccountByUserIdAndSklandId(userId, sklandId).Scan(&userAccount), chatId); err != nil {
		return err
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
			ServerName: serverName,
			PlayerName: playerName,
		}
		if err := repo.CheckDB(config.DBEngine.Table("user_player").Create(&userPlayer), chatId); err != nil {
			return err
		}
	} else {
		userPlayer.PlayerName = playerName
		userPlayer.ServerName = serverName
		if err := repo.CheckDB(config.DBEngine.Table("user_player").Save(&userPlayer), chatId); err != nil {
			return err
		}
		config.Arknights.SendText(chatId, "此角色已绑定，更新角色信息。")
		return nil
	}
	config.Arknights.SendText(chatId, "角色绑定成功！")
	delSklandId(chatId)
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

	uid := d[1]
	if err := repo.CheckDB(config.DBEngine.Exec("delete from user_player where user_number = ? and uid = ?", userId, uid), chatId); err != nil {
		return err
	}
	config.Arknights.SendText(chatId, "角色解绑成功！")
	callbackQuery.Message.Delete()
	return nil
}
