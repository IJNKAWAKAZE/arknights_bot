package lottery

import (
	"arknights_bot/plugins/messagecleaner"
	"arknights_bot/plugins/notice"
	"arknights_bot/utils/model"
	"arknights_bot/utils/render"
	"arknights_bot/utils/repo"
	"fmt"
	"log"
	"math/rand/v2"
	"strconv"
	"strings"
	"time"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

const (
	maxNumber  = 100 // 可选号码为 1 到 maxNumber
	drawCount  = 5   // 每次抽取的号码个数
	timeLayout = "2006-01-02 15:04:05"
	defaultTTL = 7 * 24 * time.Hour // 默认的报名时间
)

// 开启、停止、抽取、结束的权限在注册时由 AdminOnly 检查。
// 同一个群的命令依次执行，因此检查和写入之间不会有其他人插入。

// current 查询当前抽奖，没有时提示用户并返回 false
func current(c *tgbotapi.Context) (lottery model.GroupLottery, ok bool, err error) {
	notice.CleanCommand(c)
	lottery, ok, err = repo.GetLottery(c.ChatID())
	if err = repo.Check(err, c.ChatID()); err != nil {
		return lottery, false, err
	}
	if !ok {
		err = notice.Brief(c, "当前群组暂无正在进行的抽奖活动！")
	}
	return lottery, ok, err
}

// StartLotteryHandle 开启抽奖活动
func StartLotteryHandle(c *tgbotapi.Context) error {
	notice.CleanCommand(c)
	endTime := time.Now().Add(defaultTTL)
	if param := c.Message.CommandArguments(); param != "" {
		t, err := time.ParseInLocation(timeLayout, param, time.Local)
		if err != nil {
			return notice.Brief(c, "参数格式错误！请输入 YYYY-MM-DD HH:MM:SS 格式")
		}
		if !t.After(time.Now()) {
			return notice.Brief(c, "报名截止时间必须晚于当前时间！")
		}
		endTime = t
	}
	_, exists, err := repo.GetLottery(c.ChatID())
	if err := repo.Check(err, c.ChatID()); err != nil {
		return err
	}
	if exists {
		return notice.Brief(c, "已有正在进行的抽奖活动，请先结束当前抽奖！")
	}
	if err := repo.Check(repo.CreateLottery(c.Message.Chat, endTime), c.ChatID()); err != nil {
		return err
	}
	_, err = c.Reply(fmt.Sprintf("🎉 *抽奖活动已开启*\n\n"+
		"📅 *报名截止时间*：%s\n\n"+
		"📝 *指令说明*：\n🔹 参与选号：`/join_lottery [1-100]`\n🔹 查看详情：`/lottery_detail`\n\n"+
		"⚙️ *管理指令*：\n🔸 停止报名：`/stop_lottery`\n🔸 进行抽奖：`/lottery`\n🔸 结束抽奖：`/end_lottery`",
		tgbotapi.EscapeText(tgbotapi.ModeMarkdownV2, endTime.Format(timeLayout))), tgbotapi.WithMarkdownV2())
	return err
}

// StopLotteryHandle 停止抽奖报名
func StopLotteryHandle(c *tgbotapi.Context) error {
	lottery, ok, err := current(c)
	if err != nil || !ok {
		return err
	}
	if lottery.Status == repo.LotteryStopped {
		return notice.Brief(c, "抽奖活动已停止报名，请勿重复操作！")
	}
	if err := repo.Check(repo.SetLotteryStatus(lottery.Id, repo.LotteryStopped), c.ChatID()); err != nil {
		return err
	}
	return notice.Brief(c, "抽奖活动已停止报名！")
}

// EndLotteryHandle 结束抽奖活动
func EndLotteryHandle(c *tgbotapi.Context) error {
	lottery, ok, err := current(c)
	if err != nil || !ok {
		return err
	}
	if err := repo.Check(repo.SetLotteryStatus(lottery.Id, repo.LotteryEnded), c.ChatID()); err != nil {
		return err
	}
	return notice.Brief(c, "抽奖活动已结束！")
}

// JoinLotteryHandle 参加抽奖活动
func JoinLotteryHandle(c *tgbotapi.Context) error {
	lottery, ok, err := current(c)
	if err != nil || !ok {
		return err
	}
	if lottery.Status == repo.LotteryStopped || lottery.EndTime.Before(time.Now()) {
		return notice.Brief(c, "抽奖活动已停止报名！")
	}
	number, err := strconv.Atoi(c.Message.CommandArguments())
	if err != nil || number < 1 || number > maxNumber {
		return notice.Brief(c, fmt.Sprintf("输入的数字不合法，请输入 1-%d 之间的整数！", maxNumber))
	}
	mine, joined, err := repo.GetLotteryByUser(lottery.Id, c.UserID())
	if err := repo.Check(err, c.ChatID()); err != nil {
		return err
	}
	if joined {
		return notice.Brief(c, fmt.Sprintf("您已参加过本次抽奖，选择的数字是：%d", mine.LotteryNumber))
	}
	_, taken, err := repo.GetLotteryByNumber(lottery.Id, number)
	if err := repo.Check(err, c.ChatID()); err != nil {
		return err
	}
	if taken {
		return notice.Brief(c, fmt.Sprintf("数字 %d 已被其他用户选择，请尝试其他数字！", number))
	}
	if err := repo.Check(repo.JoinLottery(lottery.Id, c.Message.From, number), c.ChatID()); err != nil {
		return err
	}
	return notice.Brief(c, fmt.Sprintf("参与成功！您选择的数字是：%d", number))
}

// LotteryDetailHandle 查看参加详情
func LotteryDetailHandle(c *tgbotapi.Context) error {
	lottery, ok, err := current(c)
	if err != nil || !ok {
		return err
	}
	_, _ = c.API().SendChatAction(c.ChatID(), "upload_photo")
	details, err := repo.GetLotteryDetails(lottery.Id)
	if err := repo.Check(err, c.ChatID()); err != nil {
		return err
	}
	pic, err := render.Image("Lottery.tmpl", details, render.Options{Scale: 1.5})
	if err != nil {
		log.Println("生成抽奖详情图片失败:", err)
		return notice.Brief(c, "生成详情图片失败，请稍后再试！")
	}
	msg, err := c.ReplyPhoto(tgbotapi.FileBytes{Bytes: pic})
	if err != nil {
		return err
	}
	messagecleaner.AddDelQueue(msg.Chat.ID, msg.MessageID, 60)
	return nil
}

// LotteryHandle 进行抽奖
func LotteryHandle(c *tgbotapi.Context) error {
	lottery, ok, err := current(c)
	if err != nil || !ok {
		return err
	}
	var winner *model.GroupLotteryDetail
	var results []string
	for i := 1; i <= drawCount; i++ {
		number := rand.IntN(maxNumber) + 1
		detail, taken, err := repo.GetLotteryByNumber(lottery.Id, number)
		if err := repo.Check(err, c.ChatID()); err != nil {
			return err
		}
		text := "无人选择"
		switch {
		case taken && detail.Status == 0 && winner == nil:
			// 第一个没有中过奖的用户是本轮唯一中奖者
			if err := repo.Check(repo.MarkLotteryWinner(detail.Id), c.ChatID()); err != nil {
				return err
			}
			winner = &detail
			text = "中奖"
		case taken && detail.Status == 1:
			text = "已中奖"
		case taken:
			text = "已选出中奖者"
		}
		results = append(results, fmt.Sprintf("第 %d 个号码：%d — %s", i, number, text))
	}

	text := "*💎 抽奖选号结果：*\n\n" + strings.Join(results, "\n")
	if winner != nil {
		text += fmt.Sprintf("\n\n恭喜 [%s](tg://user?id=%d) 成为本次幸运儿！🎉", tgbotapi.EscapeText(tgbotapi.ModeMarkdownV2, winner.UserName), winner.UserNumber)
	} else {
		text += "\n\n很遗憾，本次无人中奖 🌚"
	}
	_, err = c.Reply(text, tgbotapi.WithMarkdownV2())
	return err
}

// CheckStopLottery 停止已到截止时间的报名
func CheckStopLottery() {
	if err := repo.StopExpiredLotteries(time.Now()); err != nil {
		log.Println("停止抽奖报名失败:", err)
	}
}
