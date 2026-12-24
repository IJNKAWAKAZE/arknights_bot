package system

import (
	"arknights_bot/config"
	"arknights_bot/utils/media"
	"arknights_bot/utils/render"
	"arknights_bot/utils/search"
	"errors"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"log"
	"sort"
	"strings"
)

// RecruitHandle 公招计算：图片附带 /recruit 命令
func RecruitHandle(c *tgbotapi.Context) error {
	photos := c.Message.Photo
	return recruit(c, lastWord(c.Message.Caption), photos[len(photos)-1].FileID)
}

// ReplyRecruitHandle 公招计算：用 /recruit 回复一张截图
func ReplyRecruitHandle(c *tgbotapi.Context) error {
	photos := c.Message.ReplyToMessage.Photo
	if len(photos) == 0 {
		_, err := c.Reply("请回复一张公招标签的截图。")
		return err
	}
	return recruit(c, lastWord(c.Message.Text), photos[len(photos)-1].FileID)
}

// lastWord 取命令的最后一段作为参数，例如 "/recruit jp" 里的 jp
func lastWord(text string) string {
	words := strings.Split(text, " ")
	return words[len(words)-1]
}

// recruitTags 从识别出的文字里找出公招标签，按出现的先后返回标准写法。
// tagMap 是配置里的"识别出的文字 → 标准写法"。
// 识别结果的格式不固定（两个标签可能在同一行、行首可能多出符号、前面可能带一段说明），
// 所以是在每一行里找标签，而不是要求整行正好等于某个标签。
func recruitTags(text string, tagMap map[string]string) []string {
	// 先找长的：「高级资深干员」里包含「资深干员」，「支援机械」里包含「支援」
	keys := make([]string, 0, len(tagMap))
	for key := range tagMap {
		if key != "" && tagMap[key] != "" {
			keys = append(keys, key)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if len(keys[i]) != len(keys[j]) {
			return len(keys[i]) > len(keys[j])
		}
		return keys[i] < keys[j]
	})

	var tags []string
	seen := map[string]bool{}
	for _, line := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' }) {
		line = strings.Join(strings.Fields(line), "") // 去掉识别时多出来的空格
		found := map[int]string{}                     // 在这一行里的位置 → 标签
		for _, key := range keys {
			for {
				at := strings.Index(line, key)
				if at < 0 {
					break
				}
				found[at] = tagMap[key]
				// 找到的部分换成空格，免得更短的标签再匹配到它
				line = line[:at] + strings.Repeat(" ", len(key)) + line[at+len(key):]
			}
		}
		positions := make([]int, 0, len(found))
		for at := range found {
			positions = append(positions, at)
		}
		sort.Ints(positions)
		for _, at := range positions {
			if tag := found[at]; !seen[tag] {
				seen[tag] = true
				tags = append(tags, tag)
			}
		}
	}
	return tags
}

// recruit 识别截图里的公招标签，回复可能出现的干员。param 为 jp 时按日服识别
func recruit(c *tgbotapi.Context, param, fileId string) error {
	file, _, err := c.Bot.DownloadFile(fileId)
	if err != nil {
		log.Println("下载文件失败:", err)
		c.Send("下载文件失败，请稍后再试")
		return err
	}
	defer file.Close()
	lang, engine := "chs", "2"
	if param == "jp" {
		lang, engine = "jpn", "1"
	}

	text, err := media.OCR(file, lang, engine)
	if err != nil {
		log.Println("图片识别失败:", err)
		tip := "识别失败，请稍后再试。"
		if errors.Is(err, media.ErrOCRBusy) {
			tip = "识别服务请求太频繁，请过几分钟再试。"
		}
		_, err := c.Reply(tip)
		return err
	}
	log.Println("识别结果:", text)
	tags := recruitTags(text, config.Get().RecruitTagMap)
	if len(tags) != 5 {
		_, err := c.Reply("标签数量错误，请更换图片。")
		return err
	}
	stop := c.UploadingPhoto()
	defer stop()
	list := matchRecruit(tags, param, search.GetRecruitOperatorList(), config.Get().RecruitMissing)
	pic, err := render.Image("Recruit.tmpl", list, render.Options{Scale: 1.5})
	if err != nil {
		log.Println("生成公招图片失败:", err)
		_, err := c.Reply(renderFailed)
		return err
	}
	_, err = c.ReplyDocument(tgbotapi.FileBytes{Bytes: pic, Name: "recruit.jpg"})
	return err
}
