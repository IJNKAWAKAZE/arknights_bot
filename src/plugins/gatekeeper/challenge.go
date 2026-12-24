package gatekeeper

import (
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"

	"arknights_bot/utils/model"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// 入群验证的题目是「部署演练」：题面是一张小地图，上面站着几位干员，各有编号和朝向。
// 新成员要按编号顺序把他们"部署"出来：先点干员所在的格子，再点朝向。
//
// 答案就画在图上，真人照着点就行；但要读图、连续点好几下，按钮还在格子和方向之间来回切换，
// 只会"看图选一个按钮"的广告机器人过不了。

const (
	fieldRows   = 3 // 地图的行数
	fieldCols   = 4 // 地图的列数
	deployCount = 3 // 要部署的干员数
	maxMistakes = 2 // 最多可以点错几次，再错就算验证失败
)

// 四个朝向，也是方向按钮的回调内容
const (
	facingUp    = "up"
	facingDown  = "down"
	facingLeft  = "left"
	facingRight = "right"
)

var facingEmoji = map[string]string{
	facingUp: "⬆️", facingDown: "⬇️", facingLeft: "⬅️", facingRight: "➡️",
}

var orderEmoji = []string{"1️⃣", "2️⃣", "3️⃣", "4️⃣", "5️⃣"}

// deployment 是题目里的一位干员：站在哪一格、朝哪边
type deployment struct {
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
	Tile   int    `json:"tile"` // 格子编号：从左上角开始一行一行数，第一格是 0
	Facing string `json:"facing"`
}

// challenge 是一道题和它的作答进度
type challenge struct {
	Deploys    []deployment `json:"deploys"`
	Done       int          `json:"done"`       // 已经部署好的干员数
	TileChosen bool         `json:"tileChosen"` // 当前这位干员的格子已经点对，接下来该点朝向
	Mistakes   int          `json:"mistakes"`   // 点错的次数
}

// newChallenge 用抽到的干员出题：每人随机分一个不重复的格子和一个朝向
func newChallenge(operators []model.Operator) challenge {
	facings := []string{facingUp, facingDown, facingLeft, facingRight}
	tiles := rand.Perm(fieldRows * fieldCols)
	var ch challenge
	for i, operator := range operators {
		ch.Deploys = append(ch.Deploys, deployment{
			Name:   operator.Name,
			Avatar: operator.Avatar,
			Tile:   tiles[i],
			Facing: facings[rand.IntN(len(facings))],
		})
	}
	return ch
}

// clickResult 是一次点击的结果
type clickResult int

const (
	clickIgnored  clickResult = iota // 点的不是当前这一步的按钮（比如该选朝向时点了格子），不算错
	clickProgress                    // 点对了，还没做完
	clickPassed                      // 全部点对，验证通过
	clickWrong                       // 点错了，从第一位干员重新开始
	clickFailed                      // 点错次数用完，验证失败
)

// tileChoice 是格子按钮的回调内容，例如第 5 格是 "t5"
func tileChoice(tile int) string {
	return "t" + strconv.Itoa(tile)
}

// click 处理一次点击，choice 是按钮的回调内容（格子 "t5" 或朝向 "up"）
func (ch *challenge) click(choice string) clickResult {
	if ch.Done >= len(ch.Deploys) {
		return clickIgnored
	}
	current := ch.Deploys[ch.Done]
	isTile := strings.HasPrefix(choice, "t")
	if isTile == ch.TileChosen {
		return clickIgnored
	}

	if !ch.TileChosen && choice == tileChoice(current.Tile) {
		ch.TileChosen = true
		return clickProgress
	}
	if ch.TileChosen && choice == current.Facing {
		ch.Done++
		ch.TileChosen = false
		if ch.Done == len(ch.Deploys) {
			return clickPassed
		}
		return clickProgress
	}

	ch.Mistakes++
	if ch.Mistakes > maxMistakes {
		return clickFailed
	}
	ch.Done, ch.TileChosen = 0, false
	return clickWrong
}

// status 说明现在该做什么
func (ch challenge) status() string {
	step := fmt.Sprintf("请点第 %d 位干员所在的格子", ch.Done+1)
	if ch.TileChosen {
		step = fmt.Sprintf("请点第 %d 位干员的朝向", ch.Done+1)
	}
	return fmt.Sprintf("已部署 %d/%d，%s。还可以点错 %d 次。", ch.Done, len(ch.Deploys), step, maxMistakes-ch.Mistakes)
}

// buttons 生成当前这一步的按钮：选格子时是和地图一样排布的格子，选朝向时是四个方向。
// data 把按钮的选择拼成回调内容。
func (ch challenge) buttons(data func(choice string) string) [][]tgbotapi.InlineKeyboardButton {
	if ch.TileChosen {
		arrow := func(facing string) tgbotapi.InlineKeyboardButton {
			return tgbotapi.NewInlineKeyboardButtonData(facingEmoji[facing], data(facing))
		}
		return [][]tgbotapi.InlineKeyboardButton{
			{arrow(facingUp)},
			{arrow(facingLeft), arrow(facingRight)},
			{arrow(facingDown)},
		}
	}

	deployed := map[int]bool{}
	for _, d := range ch.Deploys[:ch.Done] {
		deployed[d.Tile] = true
	}
	var rows [][]tgbotapi.InlineKeyboardButton
	for r := 0; r < fieldRows; r++ {
		var row []tgbotapi.InlineKeyboardButton
		for c := 0; c < fieldCols; c++ {
			tile := r*fieldCols + c
			label := "⬜"
			if deployed[tile] {
				label = "🔷"
			}
			row = append(row, tgbotapi.NewInlineKeyboardButtonData(label, data(tileChoice(tile))))
		}
		rows = append(rows, row)
	}
	return rows
}

// fieldTile 是题面图上的一格，Order 为 0 表示空格子
type fieldTile struct {
	Order  int // 第几个部署，从 1 开始
	Avatar string
	Facing string
}

// field 是题面图（Verify.tmpl）用的数据：全部格子，从左上角开始一行一行排
func (ch challenge) field() []fieldTile {
	tiles := make([]fieldTile, fieldRows*fieldCols)
	for i, d := range ch.Deploys {
		tiles[d.Tile] = fieldTile{Order: i + 1, Avatar: d.Avatar, Facing: d.Facing}
	}
	return tiles
}

// fieldText 用文字符号画出题面，题面图出不来时用它代替
func (ch challenge) fieldText() string {
	var text, facings strings.Builder
	for i, tile := range ch.field() {
		if tile.Order == 0 {
			text.WriteString("⬜")
		} else {
			text.WriteString(orderEmoji[tile.Order-1])
		}
		if (i+1)%fieldCols == 0 {
			text.WriteString("\n")
		}
	}
	for i, d := range ch.Deploys {
		facings.WriteString(" " + orderEmoji[i] + facingEmoji[d.Facing])
	}
	return text.String() + "朝向：" + facings.String()
}
