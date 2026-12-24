package birthday

import (
	"arknights_bot/config"
	"arknights_bot/utils/cache"
	"arknights_bot/utils/media"
	"arknights_bot/utils/model"
	"arknights_bot/utils/repo"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

const template = "很抱歉打断您的浏览🖐\n今天是%s的生日，把这条消息转发在五个群，%s就会从泰拉飞到你家来陪你，我试过了没有用，还会被群友骂舟批，但是今天真的是%s的生日。"

const frostNovaCaption = "很抱歉打断您的浏览🖐\n今天是霜星的上岛纪念日，把这条消息转发在五个群，霜星就会上岛来陪你，我试过了没有用，还会被群友骂舟批，但是今天真的是霜星上岛纪念日。"

// 下载图片和取当前时间，测试时替换
var (
	getImage = media.GetImg
	now      = time.Now
)

// Birthday 给开启了生日推送的群发送今天过生日的干员
func Birthday() {
	groups, err := repo.GetBirthdayGroups()
	if err != nil {
		log.Println("查询生日推送群失败:", err)
		return
	}
	if len(groups) == 0 {
		return
	}
	_, month, day := now().Date()

	// 12 月 24 日是霜星的上岛纪念日
	if month == time.December && day == 24 {
		pic, err := os.ReadFile("./assets/common/FrostNova.jpg")
		if err != nil {
			log.Println("读取霜星图片失败:", err)
		} else {
			sendToGroups(groups, []tgbotapi.RequestFileData{tgbotapi.FileBytes{Bytes: pic}}, frostNovaCaption)
		}
	}

	var operators []model.Operator
	json.Unmarshal([]byte(cache.RedisGet(fmt.Sprintf("birthday:%d月%d日", month, day))), &operators)
	var names []string
	var files []tgbotapi.RequestFileData
	for _, operator := range operators {
		// 没有立绘或立绘下载不到的干员无法配图
		if len(operator.Skins) == 0 {
			continue
		}
		pic := getImage(operator.Skins[0].Url)
		if len(pic) == 0 {
			log.Println("生日祝福：下载立绘失败:", operator.Name)
			continue
		}
		names = append(names, operator.Name)
		files = append(files, tgbotapi.FileBytes{Bytes: pic})
	}
	if len(files) == 0 {
		return
	}
	name := strings.Join(names, "、")
	sendToGroups(groups, files, fmt.Sprintf(template, name, name, name))
}

// sendToGroups 把同一组图片发到每个群。
// 图片只上传一次：第一个群发送成功后记下 Telegram 返回的 file_id，后面的群直接用它发。
func sendToGroups(groups []int64, files []tgbotapi.RequestFileData, caption string) {
	uploaded := false
	for _, group := range groups {
		messages, err := config.Arknights.SendAlbumTo(group, files, tgbotapi.WithCaption(caption))
		if err != nil {
			log.Println("发送生日祝福失败:", group, err)
			continue
		}
		if uploaded {
			continue
		}
		if ids := photoFileIDs(messages); len(ids) == len(files) {
			files = ids
			uploaded = true
		}
	}
}

// photoFileIDs 取出每条消息里图片的 file_id（一张图有多个尺寸，取最大的那个）
func photoFileIDs(messages []tgbotapi.Message) []tgbotapi.RequestFileData {
	var ids []tgbotapi.RequestFileData
	for _, message := range messages {
		if len(message.Photo) == 0 {
			continue
		}
		ids = append(ids, tgbotapi.FileID(message.Photo[len(message.Photo)-1].FileID))
	}
	return ids
}
