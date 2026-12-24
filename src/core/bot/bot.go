package bot

import (
	"arknights_bot/config"
	"arknights_bot/plugins/account"
	"arknights_bot/plugins/apremind"
	"arknights_bot/plugins/enemy"
	"arknights_bot/plugins/gatekeeper"
	"arknights_bot/plugins/lottery"
	"arknights_bot/plugins/notice"
	"arknights_bot/plugins/operator"
	"arknights_bot/plugins/player"
	"arknights_bot/plugins/sign"
	"arknights_bot/plugins/skin"
	"arknights_bot/plugins/system"
	"github.com/spf13/viper"
	"log"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// Serve TG机器人阻塞监听
func Serve() {
	log.Println("机器人启动成功")
	b := config.Arknights
	b.Debug = viper.GetBool("bot.debug")
	b.IgnoreChannelCMD = true
	b.OnDenied = denied
	b.Group(AsyncControl).OnJoinRequest(gatekeeper.JoinRequestHandle)
	b.Group(AsyncControl).OnNewMember(gatekeeper.NewMemberHandle)
	b.Group(AsyncControl).OnLeftMember(gatekeeper.LeftMemberHandle)

	// callback
	b.Group(AsyncControl).Callback("verify", gatekeeper.CallBackData)
	b.Group(AsyncControl).Callback("request", gatekeeper.RequestCallBackData)
	b.Group(Async).Callback("chooseServer", account.ChooseServer)
	b.Group(Async).Callback("bind", account.ChoosePlayer)
	b.Group(Async).Callback("qrLogin", account.QRLoginHandle)
	b.Group(Async).Callback("unbind", account.UnbindPlayer)
	b.Group(Async).Callback("sign", sign.SignPlayer)
	b.Group(Async).Callback("player", player.SelectPlayer)
	b.Group(Async).Callback("report", system.Report)

	// InlineQuery
	b.Group(Async).Inline("干员", operator.InlineOperator)
	b.Group(Async).Inline("皮肤", skin.InlineSkin)
	b.Group(Async).Inline("敌人", enemy.InlineEnemy)

	// 私聊
	b.Group(Async).PrivateCommand("start", system.HelpHandle)
	b.Group(Async).PrivateCommand("cancel", account.CancelHandle)
	b.Group(Async).PrivateCommand("bind", account.BindHandle)
	b.Group(Async).PrivateCommand("unbind", account.UnbindHandle)
	b.Group(Async).PrivateCommand("reset_token", account.SetTokenHandle)
	b.Group(Async).PrivateCommand("import_gacha", player.ImportGachaHandle)
	b.Group(Async).PrivateCommand("export_gacha", player.ExportGachaHandle)

	// wait
	b.Group(Async).Wait(account.WaitSetToken, account.SetToken)
	b.Group(Async).Wait(account.WaitResetToken, account.ResetToken)
	b.Group(Async).Wait(player.ImportGachaWait, player.ImportGachaFile)

	// 普通
	b.Group(Async).Command("help", system.HelpHandle)
	b.Group(Async).Command("ping", system.PingHandle)
	b.Group(Async).Command("tag", system.TagHandle)
	b.Group(Async).Command("sign", sign.SignHandle)
	b.Group(Async).Command("ap", apremind.ApHandle)
	b.Group(Async).Command("state", player.StateHandle)
	b.Group(Async).Command("box", player.BoxHandle)
	b.Group(Async).Command("box_detail", player.BoxDetailHandle)
	b.Group(Async).Command("box_summary", player.BoxSummaryHandle)
	b.Group(Async).Command("missing", player.MissingHandle)
	b.Group(Async).Command("card", player.CardHandle)
	b.Group(Async).Command("base", player.BaseHandle)
	b.Group(Async).Command("gacha", player.GachaHandle)
	b.Group(Async).Command("operator", operator.OperatorHandle)
	b.Group(Async).Command("skin", skin.SkinHandle)
	b.Group(Async).Command("enemy", enemy.EnemyHandle)
	b.Group(Async).Command("report", system.ReportHandle)
	b.Group(Async).Command("quiz", system.QuizHandle)
	b.Group(Async).Command("redeem", player.RedeemHandle)
	b.Group(Async).Command("headhunt", system.HeadhuntHandle)
	b.Group(Async).Command("calendar", system.CalendarHandle)
	b.Group(Async).Command("depot", player.DepotHandle)
	b.Group(Async).Command("join_lottery", lottery.JoinLotteryHandle)
	b.Group(Async).Command("lottery_detail", lottery.LotteryDetailHandle)

	// 图片
	b.Group(Async).PhotoCommand("/recruit", system.RecruitHandle)
	//回复
	b.Group(Async).ReplyCommand("/recruit", system.ReplyRecruitHandle)

	// 群管理员
	admin := b.Group(AsyncControl, tgbotapi.AdminOnly(0))
	admin.Command("news", system.NewsHandle)
	admin.Command("birthday", system.BirthdayHandle)
	admin.Command("request_mode", system.RequestModeHandle)
	admin.Command("reg", system.RegulationHandle)
	admin.Command("welcome", system.WelcomeHandle)

	// 有封禁权限的管理员
	moderator := b.Group(Async, tgbotapi.AdminOnly(tgbotapi.AdminCanRestrictMembers))
	moderator.Command("start_lottery", lottery.StartLotteryHandle)
	moderator.Command("stop_lottery", lottery.StopLotteryHandle)
	moderator.Command("end_lottery", lottery.EndLotteryHandle)
	moderator.Command("lottery", lottery.LotteryHandle)

	// 仅拥有者
	owner := b.Group(Async, tgbotapi.OwnerOnly())
	owner.Command("update", system.UpdateHandle)
	owner.Command("sign_all", sign.SignAllHandle)
	owner.Command("clear", system.ClearHandle)
	b.Group(AsyncControl, tgbotapi.OwnerOnly()).Command("kill", system.KillHandle)

	// 继续重启前没有完成的入群验证
	gatekeeper.Restore()
	b.Run()
}

// denied 在没有权限时提示用户
func denied(c *tgbotapi.Context, reason tgbotapi.Denial) {
	text := tgbotapi.DefaultDeniedText(reason)
	// 绑定给用户的按钮都是"选择角色"
	if reason == tgbotapi.DeniedNotButtonOwner {
		text = "这不是你的角色！"
	}
	if c.CallbackQuery != nil {
		_ = c.Alert(text)
		return
	}
	if c.Message != nil {
		notice.CleanCommand(c)
		if err := notice.Brief(c, text); err != nil {
			log.Println("发送无权限提示失败:", err)
		}
	}
}
