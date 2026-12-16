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
	b.JoinRequestProcessor(asyncControl(gatekeeper.JoinRequestHandle))
	b.NewMemberProcessor(asyncControl(gatekeeper.NewMemberHandle))
	b.LeftMemberProcessor(asyncControl(gatekeeper.LeftMemberHandle))

	// callback
	b.NewCallBackProcessor("verify", asyncControl(gatekeeper.CallBackData))
	b.NewCallBackProcessor("request", asyncControl(gatekeeper.RequestCallBackData))
	b.NewCallBackProcessor("chooseServer", async(account.ChooseServer))
	b.NewCallBackProcessor("bind", async(account.ChoosePlayer))
	b.NewCallBackProcessor("qrLogin", async(account.QRLoginHandle))
	b.NewCallBackProcessor("unbind", async(account.UnbindPlayer))
	b.Group(Async).Callback("sign", sign.SignPlayer)
	b.Group(Async).Callback("player", player.SelectPlayer)
	b.NewCallBackProcessor("report", async(system.Report))

	// InlineQuery
	b.NewInlineQueryProcessor("干员", async(operator.InlineOperator))
	b.NewInlineQueryProcessor("皮肤", async(skin.InlineSkin))
	b.NewInlineQueryProcessor("敌人", async(enemy.InlineEnemy))

	// 私聊
	b.NewPrivateCommandProcessor("start", async(system.HelpHandle))
	b.NewPrivateCommandProcessor("cancel", async(account.CancelHandle))
	b.NewPrivateCommandProcessor("bind", async(account.BindHandle))
	b.NewPrivateCommandProcessor("unbind", async(account.UnbindHandle))
	b.NewPrivateCommandProcessor("reset_token", async(account.SetTokenHandle))
	b.Group(Async).PrivateCommand("import_gacha", player.ImportGachaHandle)
	b.Group(Async).PrivateCommand("export_gacha", player.ExportGachaHandle)

	// wait
	b.Group(Async).Wait(account.WaitSetToken, account.SetToken)
	b.Group(Async).Wait(account.WaitResetToken, account.ResetToken)
	b.Group(Async).Wait(player.ImportGachaWait, player.ImportGachaFile)

	// 普通
	b.NewCommandProcessor("help", async(system.HelpHandle))
	b.NewCommandProcessor("ping", async(system.PingHandle))
	b.Group(Async).Command("tag", system.TagHandle)
	b.Group(Async).Command("sign", sign.SignHandle)
	b.NewCommandProcessor("ap", async(apremind.ApHandle))
	b.Group(Async).Command("state", player.StateHandle)
	b.Group(Async).Command("box", player.BoxHandle)
	b.Group(Async).Command("box_detail", player.BoxDetailHandle)
	b.Group(Async).Command("box_summary", player.BoxSummaryHandle)
	b.Group(Async).Command("missing", player.MissingHandle)
	b.Group(Async).Command("card", player.CardHandle)
	b.Group(Async).Command("base", player.BaseHandle)
	b.Group(Async).Command("gacha", player.GachaHandle)
	b.NewCommandProcessor("operator", async(operator.OperatorHandle))
	b.NewCommandProcessor("skin", async(skin.SkinHandle))
	b.NewCommandProcessor("enemy", async(enemy.EnemyHandle))
	b.NewCommandProcessor("report", async(system.ReportHandle))
	b.Group(Async).Command("quiz", system.QuizHandle)
	b.Group(Async).Command("redeem", player.RedeemHandle)
	b.Group(Async).Command("headhunt", system.HeadhuntHandle)
	b.NewCommandProcessor("calendar", async(system.CalendarHandle))
	b.Group(Async).Command("depot", player.DepotHandle)
	b.Group(Async).Command("join_lottery", lottery.JoinLotteryHandle)
	b.Group(Async).Command("lottery_detail", lottery.LotteryDetailHandle)

	// 图片
	b.NewPhotoMessageProcessor("/recruit", async(system.RecruitHandle))
	//回复
	b.NewReplyMessageProcessor("/recruit", async(system.ReplyRecruitHandle))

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
