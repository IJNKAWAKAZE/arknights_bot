package apremind

import (
	"container/heap"
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"arknights_bot/config"
	"arknights_bot/plugins/account"
	"arknights_bot/plugins/skland"
	"arknights_bot/utils/cache"
	"arknights_bot/utils/repo"
)

const apRecoverySeconds = 360 // 1 AP per 6 minutes
const defaultApThreshold = 80 // default AP threshold percentage

// calcCurrentAp returns the current AP accounting for the time elapsed since the
// last AP recovery tick. It clamps the result to [0, maxAp] and silently skips
// the elapsed calculation when lastApAddTime is invalid (zero or in the future).
func calcCurrentAp(current, maxAp, lastApAddTime int, now int64) int {
	elapsedAp := 0
	if lastApAddTime > 0 {
		elapsed := now - int64(lastApAddTime)
		if elapsed > 0 {
			elapsedAp = int(elapsed / apRecoverySeconds)
		}
	}
	result := current + elapsedAp
	if result < 0 {
		result = 0
	}
	if result > maxAp {
		result = maxAp
	}
	return result
}

// ---------------------------------------------------------------------------
// CSP command types
// ---------------------------------------------------------------------------

type apCommandType int

const (
	cmdSchedule apCommandType = iota // Schedule/reschedule a user's AP check
	cmdCancel                        // Cancel and remove a user's AP check
)

type apCommand struct {
	typ        apCommandType
	userNumber int64
}

// ---------------------------------------------------------------------------
// Scheduler (single consumer goroutine owns all mutable state)
// ---------------------------------------------------------------------------

// apScheduler manages the AP check priority queue with CSP architecture.
// All queue mutations happen exclusively in the consumer goroutine.
type apScheduler struct {
	stop     chan struct{}
	done     chan struct{}
	stopOnce sync.Once
	queue    ApCheckHeap
	userSet  map[int64]*ApCheckItem // 记录当前队列中的用户
	cmdCh    chan apCommand         // 调度指令通道
}

var scheduler *apScheduler

// ---------------------------------------------------------------------------
// Public API (thread-safe – communicate via channel)
// ---------------------------------------------------------------------------

// InitApRemind initializes the AP reminder scheduler and starts the consumer.
// Called once at startup.
func InitApRemind() {
	scheduler = &apScheduler{
		stop: make(chan struct{}), done: make(chan struct{}),
		queue:   make(ApCheckHeap, 0),
		userSet: make(map[int64]*ApCheckItem),
		cmdCh:   make(chan apCommand, 100),
	}
	heap.Init(&scheduler.queue)

	// Pre-load all users with AP remind enabled into the queue.
	var users []UserApRemind
	res := repo.GetApRemindUsers().Scan(&users)
	if res.Error != nil {
		log.Println("加载理智提醒用户失败:", res.Error)
	}
	if res.RowsAffected > 0 {
		log.Println("初始化理智提醒调度器...")
		for _, user := range users {
			item := &ApCheckItem{
				UserNumber:    user.UserNumber,
				NextCheckTime: time.Now(),
			}
			heap.Push(&scheduler.queue, item)
			scheduler.userSet[user.UserNumber] = item
		}
		log.Printf("已加载 %d 个理智提醒用户到调度队列", len(users))
	}

	// Start the single consumer goroutine.
	go scheduler.run()
}

// ScheduleNextApCheck adds/reschedules an AP check for a user.
func ScheduleNextApCheck(userNumber int64) {
	if scheduler == nil {
		return
	}
	scheduler.submit(apCommand{typ: cmdSchedule, userNumber: userNumber})
}

// CancelApCheck cancels a user's AP check and removes them from the scheduler.
func CancelApCheck(userNumber int64) {
	if scheduler == nil {
		return
	}
	scheduler.submit(apCommand{typ: cmdCancel, userNumber: userNumber})
}

// ---------------------------------------------------------------------------
// Consumer loop
// ---------------------------------------------------------------------------

func (s *apScheduler) run() {
	defer close(s.done)
	for {
		var timerCh <-chan time.Time
		var timer *time.Timer

		if s.queue.Len() > 0 {
			delay := time.Until(s.queue[0].NextCheckTime)
			if delay <= 0 {
				s.processNext()
				continue
			}
			timer = time.NewTimer(delay)
			timerCh = timer.C
		}

		// timerCh is nil when queue is empty → that case blocks forever,
		// so we only wake on a command.
		select {
		case <-s.stop:
			if timer != nil {
				timer.Stop()
			}
			return
		case <-timerCh:
			s.processNext()
		case cmd := <-s.cmdCh:
			if timer != nil {
				timer.Stop()
			}
			s.handleCommand(cmd)
		}
	}
}

func (s *apScheduler) handleCommand(cmd apCommand) {
	switch cmd.typ {
	case cmdSchedule:
		s.scheduleUser(cmd.userNumber, time.Now())
	case cmdCancel:
		s.removeUser(cmd.userNumber)
	}
}

// ---------------------------------------------------------------------------
// Queue operations (consumer goroutine only)
// ---------------------------------------------------------------------------

func (s *apScheduler) scheduleUser(userNumber int64, checkTime time.Time) {
	if existing, ok := s.userSet[userNumber]; ok {
		existing.NextCheckTime = checkTime
		heap.Fix(&s.queue, existing.heapIndex)
	} else {
		item := &ApCheckItem{
			UserNumber:    userNumber,
			NextCheckTime: checkTime,
		}
		heap.Push(&s.queue, item)
		s.userSet[userNumber] = item
	}
	log.Printf("理智提醒：用户 %d 下次检查时间：%s",
		userNumber, checkTime.Format("2006-01-02 15:04:05"))
}

func (s *apScheduler) removeUser(userNumber int64) {
	if item, ok := s.userSet[userNumber]; ok {
		heap.Remove(&s.queue, item.heapIndex)
		delete(s.userSet, userNumber)
	}
}

// ---------------------------------------------------------------------------
// Processing (consumer goroutine – serialises all API calls)
// ---------------------------------------------------------------------------

func (s *apScheduler) processNext() {
	if s.queue.Len() == 0 {
		return
	}

	item := heap.Pop(&s.queue).(*ApCheckItem)
	delete(s.userSet, item.UserNumber)

	// Beta-distributed random delay to avoid API rate-limiting.
	delay := betaDelay()
	log.Printf("理智提醒：用户 %d API请求延迟 %.1f秒", item.UserNumber, delay.Seconds())
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-s.stop:
		return
	case <-timer.C:
	}

	if next, ok := s.checkUser(item.UserNumber); ok {
		s.scheduleUser(item.UserNumber, time.Now().Add(next))
	}
}

const (
	retryDelay = 30 * time.Minute // 查询失败后的重试间隔
	maxRecheck = 4 * time.Hour    // 提醒过之后多久再看一次理智有没有用掉
)

// getPlayerInfo 查询角色信息，测试时替换
var getPlayerInfo = skland.GetPlayerInfo

// checkUser 检查用户的所有角色，返回多久后再检查。用户已关闭提醒时 ok 为 false。
// 设置、角色和凭据每次都从数据库读取，重设 token、解绑后下一次检查就会生效。
func (s *apScheduler) checkUser(userNumber int64) (next time.Duration, ok bool) {
	var user UserApRemind
	res := repo.GetApRemindByUserId(userNumber).Scan(&user)
	if res.Error != nil {
		log.Println("理智提醒：查询设置失败:", res.Error)
		return retryDelay, true
	}
	if res.RowsAffected == 0 {
		return 0, false
	}
	threshold := user.ApThreshold
	if threshold == 0 {
		threshold = defaultApThreshold
	}
	var players []account.UserPlayer
	if err := repo.GetPlayersByUserId(userNumber).Scan(&players).Error; err != nil {
		log.Println("理智提醒：查询角色失败:", err)
		return retryDelay, true
	}

	next = maxRecheck
	checked := false
	for _, player := range players {
		select {
		case <-s.stop:
			return next, true
		default:
		}
		wait, err := checkPlayer(userNumber, player, threshold)
		if err != nil {
			log.Println("理智提醒：检查角色失败:", player.PlayerName, err)
			continue
		}
		checked = true
		next = min(next, wait)
	}
	// 只有全部失败才缩短间隔，避免一个失效的角色让其他角色被频繁查询
	if len(players) > 0 && !checked {
		next = retryDelay
	}
	return max(next, time.Minute), true
}

// checkPlayer 检查一个角色，达到阈值时提醒一次，返回多久后再检查
func checkPlayer(userNumber int64, player account.UserPlayer, threshold int) (time.Duration, error) {
	var ua account.UserAccount
	res := repo.GetAccountByUid(userNumber, player.Uid).Scan(&ua)
	if res.Error != nil {
		return 0, res.Error
	}
	if res.RowsAffected == 0 {
		return 0, errors.New("没有对应的账号")
	}
	var ska skland.Account
	ska.Hypergryph.Token = ua.HypergryphToken
	ska.Skland.Token = ua.SklandToken
	ska.Skland.Cred = ua.SklandCred
	pd, _, err := getPlayerInfo(player.Uid, ska, ua.ServerName)
	if err != nil {
		return 0, err
	}
	repo.UpdatePlayerName(player.Uid, pd.Status.Name)

	ap := pd.Status.Ap
	if ap.Max == 0 {
		return 0, errors.New("没有理智数据")
	}
	now := time.Now().Unix()
	current := calcCurrentAp(ap.Current, ap.Max, ap.LastApAddTime, now)
	target := max(ap.Max*threshold/100, 1)
	key := notifiedKey(userNumber)

	if current < target {
		cache.RedisDelSetItem(key, player.Uid)
		return untilTarget(current, target, ap.LastApAddTime, now), nil
	}
	if !cache.RedisSetIsExists(key, player.Uid) {
		if _, err := config.Arknights.SendText(userNumber, fmt.Sprintf(
			"⚡ 理智提醒\n角色 %s 当前理智：%d/%d (%d%%)\n已达到设定阈值 %d%%",
			player.PlayerName, current, ap.Max, current*100/ap.Max, threshold,
		)); err != nil {
			return 0, fmt.Errorf("发送理智通知失败: %w", err)
		}
		cache.RedisAddSet(key, player.Uid)
		log.Printf("理智提醒：用户 %d 角色 %s 理智已达阈值，已通知", userNumber, player.PlayerName)
	}
	return recheckDelay(target), nil
}

// untilTarget 计算理智恢复到目标值还要多久
func untilTarget(current, target, lastApAddTime int, now int64) time.Duration {
	seconds := int64(target-current) * apRecoverySeconds
	// 扣掉当前这一点已经恢复的时间
	if elapsed := now - int64(lastApAddTime); lastApAddTime > 0 && elapsed > 0 {
		seconds -= elapsed % apRecoverySeconds
	}
	return time.Duration(seconds)*time.Second + 30*time.Second
}

// recheckDelay 是提醒之后的复查间隔：取恢复到目标值所需时间的一半，
// 这样理智用掉后不会在两次复查之间又悄悄恢复满。
func recheckDelay(target int) time.Duration {
	half := time.Duration(target*apRecoverySeconds/2) * time.Second
	return min(max(half, retryDelay), maxRecheck)
}

// notifiedKey 记录已经提醒过、理智还没用掉的角色
func notifiedKey(userNumber int64) string {
	return fmt.Sprintf("apNotified:%d", userNumber)
}

// StopApRemind 取消尚未完成的延迟等待，并等待当前 API 调用结束。
func StopApRemind(ctx context.Context) error {
	if scheduler == nil {
		return nil
	}
	return scheduler.shutdown(ctx)
}
func (s *apScheduler) shutdown(ctx context.Context) error {
	s.stopOnce.Do(func() { close(s.stop) })
	select {
	case <-s.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (s *apScheduler) submit(cmd apCommand) {
	select {
	case <-s.stop:
		return
	default:
	}
	select {
	case <-s.stop:
	case s.cmdCh <- cmd:
	}
}
