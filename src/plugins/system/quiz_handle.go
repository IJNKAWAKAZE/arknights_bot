package system

import (
	"arknights_bot/config"
	"arknights_bot/plugins/messagecleaner"
	"arknights_bot/plugins/notice"
	"arknights_bot/utils/cache"
	"arknights_bot/utils/httpx"
	"arknights_bot/utils/media"
	"arknights_bot/utils/search"
	"fmt"
	"github.com/PuerkitoBio/goquery"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"github.com/spf13/viper"
	"log"
	"math/rand/v2"
	"strings"
)

// quizOptions 是每道题的选项数
const quizOptions = 6

// QuizHandle 云玩家检测
func QuizHandle(c *tgbotapi.Context) error {
	chatId := c.ChatID()
	param := c.Message.CommandArguments()
	key := fmt.Sprintf("quiz:%d", chatId)
	tip := func(text string) error {
		return notice.Send(c, notice.Notice{Text: text, NoReply: true, AutoClean: true})
	}

	c.Message.Delete()

	if param == "on" || param == "off" {
		if !config.Arknights.IsAdmin(chatId, c.UserID()) {
			return tip("无使用权限！")
		}
		cache.RedisSet(key, param, 0)
		if param == "on" {
			return tip("云玩家检测已开启！")
		}
		return tip("云玩家检测已关闭！")
	}
	if cache.RedisGet(key) == "off" {
		return tip("云玩家检测功能已关闭！")
	}

	_, _ = config.Arknights.SendChatAction(chatId, "typing")

	options := search.RandomOperators(quizOptions)
	if len(options) < quizOptions {
		return tip("干员数据不足，请稍后再试。")
	}
	answer := rand.IntN(len(options))
	correct := options[answer]
	// 困难模式使用默认立绘，其他模式随机皮肤
	painting := correct.Skins[0].Url
	if skin := correct.Skins[rand.IntN(len(correct.Skins))].Url; skin != "" && param != "h" && param != "ex" {
		painting = skin
	}

	pollText := "请选择上图干员的正确名字"

	var pollMedia *tgbotapi.InputPollMedia
	if param != "vc" && param != "vj" {
		var pic []byte
		switch param {
		case "h":
			pic = media.ImgConvert(painting)
		case "ex":
			pic = media.CutImg(painting)
		default:
			pic = media.GetImg(painting)
		}
		if len(pic) == 0 {
			return tip("获取立绘失败，请稍后再试。")
		}
		pollMedia = &tgbotapi.InputPollMedia{
			Value: tgbotapi.NewInputMediaPhoto(tgbotapi.FileBytes{Bytes: pic}),
		}
	}
	if param == "vc" || param == "vj" {
		var voiceList []string
		resp, err := httpx.Open(viper.GetString("api.wiki") + correct.Name + "/语音记录")
		if err != nil {
			log.Println("获取语音记录失败:", correct.Name, err)
			return tip("获取语音失败，请稍后再试。")
		}
		defer resp.Body.Close()
		doc, err := goquery.NewDocumentFromReader(resp.Body)
		if err != nil {
			return err
		}
		d := doc.Find("#voice-data-root")
		voiceKey, _ := d.Attr("data-voice-key")
		voiceBase, _ := d.Attr("data-voice-base")
		voiceType := "voice/"
		if strings.Contains(voiceBase, "中文-普通话") {
			voiceType = "voice_cn/"
		}
		if param == "vj" {
			voiceType = "voice/"
		}
		doc.Find(".voice-data-item").Each(func(i int, selection *goquery.Selection) {
			voiceIndex, _ := selection.Attr("data-voice-index")
			voiceList = append(voiceList, voiceIndex)
		})
		if len(voiceList) == 0 {
			log.Println("没有语音记录:", correct.Name)
			return tip("获取语音失败，请稍后再试。")
		}
		voiceUrl := tgbotapi.FileURL(viper.GetString("api.voice_data") + voiceType + voiceKey + "/cn_" + fmt.Sprintf("%03s", voiceList[rand.IntN(len(voiceList))]) + ".mp3")
		sendVoice := tgbotapi.NewVoice(chatId, voiceUrl)
		v, err := config.Arknights.Send(sendVoice)
		if err != nil {
			log.Printf("发送语音失败：%s，原因：%s", voiceUrl, err.Error())
			return tip("获取语音失败，请稍后再试。")
		}
		messagecleaner.AddDelQueue(chatId, v.MessageID, 300)
		pollText = "听语音选择干员的正确名字"
	}
	poll := tgbotapi.NewPoll(chatId, pollText)
	poll.IsAnonymous = false
	poll.Type = "quiz"
	poll.CorrectOptionID = int64(answer)
	poll.Media = pollMedia
	var pollOptions []string
	for _, v := range options {
		pollOptions = append(pollOptions, v.Name)
	}
	poll.Options = pollOptions
	p, err := config.Arknights.Send(poll)
	if err != nil {
		return err
	}
	messagecleaner.AddDelQueue(chatId, p.MessageID, 300)
	return nil
}
