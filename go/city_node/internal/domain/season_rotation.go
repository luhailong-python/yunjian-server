package domain

import (
	"strings"
	"time"
)

// 借鉴 xuanming season-ten-seasons-infinite-cycle-v4 与 anti-chore-remediation-v1：
//   1. 多季差异化主题池无限期号自动循环（零人工排期维护）
//   2. 轻进度 12 点（无每日打卡上限），打满后溢出点数免费自动「往季永久徽章追忆」（彻底消除新玩家/回流玩家绝版焦虑）
//   3. 3 周滚存蓄水池（每周 +14、最高滚存 3 周 = 42，出差/忙工作不亏额度，彻底杜绝每日清零上班感）

const (
	SeasonGoalPoints        = 12
	SeasonCycleDurationDays = 28
	FestivalBeastTargetWins = 3
	FestivalBeastBadgeID    = "badge_festival_nian"

	RolloverWeeklyAdQuota = 14
	RolloverAdMaxWeeks    = 3
	RolloverAdMaxPool     = RolloverWeeklyAdQuota * RolloverAdMaxWeeks // 42
)

type SeasonThemeDef struct {
	SeasonID    string `json:"seasonId"`
	Title       string `json:"title"`
	BadgeID     string `json:"badgeId"`
	BadgeName   string `json:"badgeName"`
	Description string `json:"description"`
	GoalPoints  int    `json:"goalPoints"`
	CombatBonus int    `json:"combatBonus"` // 硬约束永久为 0，绝不卖数值
}

type ActiveSeasonState struct {
	SeasonTerm     int            `json:"seasonTerm"` // 无限递增届号：1, 2, 3, ...
	CycleIndex     int            `json:"cycleIndex"` // 循环轮次：第 1 轮、第 2 轮...
	PoolSize       int            `json:"poolSize"`
	Theme          SeasonThemeDef `json:"theme"`
	TermStartUnix  int64          `json:"termStartUnix"`
	TermEndUnix    int64          `json:"termEndUnix"`
	GoalPoints     int            `json:"goalPoints"`
	ZeroDailyChore bool           `json:"zeroDailyChore"`
	ZeroPayToWin   bool           `json:"zeroPayToWin"`
}

type SeasonStatusResponse struct {
	Ok                 bool              `json:"ok"`
	ActiveSeason       ActiveSeasonState `json:"activeSeason"`
	AllSeasonThemes    []SeasonThemeDef  `json:"allSeasonThemes"`
	FestivalTargetWins int               `json:"festivalTargetWins"`
	FestivalBadgeID    string            `json:"festivalBadgeId"`
	RolloverAdMaxPool  int               `json:"rolloverAdMaxPool"`
	RolloverAdMaxWeeks int               `json:"rolloverAdMaxWeeks"`
}

type SetRecallBadgeRequest struct {
	TargetSeasonID string `json:"targetSeasonId"`
}

var rotatingSeasonPool = []SeasonThemeDef{
	{
		SeasonID:    "season_spring_fortune",
		Title:       "新春招财季",
		BadgeID:     "badge_season_spring_fortune",
		BadgeName:   "金元宝祥云徽",
		Description: "道家新春招财纳福季：任意守城/演武自然累积 12 点轻进度，永久解锁纯外观祥云徽章（0 数值）。",
		GoalPoints:  SeasonGoalPoints,
		CombatBonus: 0,
	},
	{
		SeasonID:    "season_thunder_trial",
		Title:       "紫霄雷劫季",
		BadgeID:     "badge_season_thunder_trial",
		BadgeName:   "五雷天师徽",
		Description: "雷法天劫试炼季：无每日上限、随时开玩，满 12 点永久解锁五雷天师纪念徽章（0 数值）。",
		GoalPoints:  SeasonGoalPoints,
		CombatBonus: 0,
	},
	{
		SeasonID:    "season_frost_river",
		Title:       "寒江玄水季",
		BadgeID:     "badge_season_frost_river",
		BadgeName:   "玄冰镇海徽",
		Description: "玄水镇城主题季：寒江水脉静守安澜，满 12 点永久解锁玄冰镇海纪念徽章（0 数值）。",
		GoalPoints:  SeasonGoalPoints,
		CombatBonus: 0,
	},
	{
		SeasonID:    "season_crimson_forge",
		Title:       "丹火炼城季",
		BadgeID:     "badge_season_crimson_forge",
		BadgeName:   "赤霄炼城徽",
		Description: "丹炉离火主题季：满 12 点永久解锁赤霄炼城纪念徽章；满级后自动溢出免费追忆往季未解锁徽章。",
		GoalPoints:  SeasonGoalPoints,
		CombatBonus: 0,
	},
	{
		SeasonID:    "season_wuxing_harmony",
		Title:       "五行归元季",
		BadgeID:     "badge_season_wuxing_harmony",
		BadgeName:   "太极归元徽",
		Description: "五行相生归元季：零打卡焦虑、全员免费可得永久太极归元徽章（0 数值）。",
		GoalPoints:  SeasonGoalPoints,
		CombatBonus: 0,
	},
}

func AllSeasonThemes() []SeasonThemeDef {
	out := make([]SeasonThemeDef, len(rotatingSeasonPool))
	copy(out, rotatingSeasonPool)
	return out
}

func LookupSeasonTheme(seasonID string) (SeasonThemeDef, bool) {
	id := strings.TrimSpace(seasonID)
	for _, s := range rotatingSeasonPool {
		if s.SeasonID == id {
			return s, true
		}
	}
	return SeasonThemeDef{}, false
}

// ResolveActiveSeason 确定性无限循环排期（每 28 天自动切届，锚定 2026-11-30 05:00 UTC+8，零人工干预）
func ResolveActiveSeason(now time.Time) ActiveSeasonState {
	anchor := time.Date(2026, 11, 29, 21, 0, 0, 0, time.UTC).Unix() // 2026-11-30 05:00 UTC+8
	periodSec := int64(SeasonCycleDurationDays) * 86400
	nowSec := now.Unix()
	elapsedIdx := int64(0)
	if nowSec > anchor {
		elapsedIdx = (nowSec - anchor) / periodSec
	}
	poolLen := int64(len(rotatingSeasonPool))
	theme := rotatingSeasonPool[int(elapsedIdx%poolLen)]
	termStart := anchor + elapsedIdx*periodSec
	return ActiveSeasonState{
		SeasonTerm:     int(elapsedIdx) + 1,
		CycleIndex:     int(elapsedIdx/poolLen) + 1,
		PoolSize:       int(poolLen),
		Theme:          theme,
		TermStartUnix:  termStart,
		TermEndUnix:    termStart + periodSec,
		GoalPoints:     SeasonGoalPoints,
		ZeroDailyChore: true,
		ZeroPayToWin:   true,
	}
}

// ResolveRolloverAdQuota 借鉴 xuanming anti-chore-remediation-v1 的 3 周滚存蓄水池算法：
//   - UTC+8 周一 05:00 每自然周自动注入 +14 次纯自愿激励视频额度，最多滚存 3 周（封顶 42）；
//   - 新号首周为单周额度 14（防首日突增）；时钟回拨不重置、不增池；离开 2~3 周回归零亏损。
func ResolveRolloverAdQuota(prevWeekStartUnix int64, prevRemaining int, now time.Time) (int64, int) {
	const (
		daySec               int64 = 86400
		weekSec              int64 = 7 * daySec
		firstMonday05Utc8Sec int64 = 3*daySec + 21*3600
	)
	nowSec := now.Unix()
	curWeekStart := firstMonday05Utc8Sec
	if nowSec > firstMonday05Utc8Sec {
		curWeekStart = firstMonday05Utc8Sec + ((nowSec-firstMonday05Utc8Sec)/weekSec)*weekSec
	}
	if prevWeekStartUnix <= 0 {
		return curWeekStart, RolloverWeeklyAdQuota
	}
	if curWeekStart < prevWeekStartUnix {
		// 抗时钟回拨：保持原值不膨胀
		if prevRemaining < 0 {
			prevRemaining = 0
		}
		if prevRemaining > RolloverAdMaxPool {
			prevRemaining = RolloverAdMaxPool
		}
		return prevWeekStartUnix, prevRemaining
	}
	if curWeekStart == prevWeekStartUnix {
		if prevRemaining < 0 {
			prevRemaining = 0
		}
		if prevRemaining > RolloverAdMaxPool {
			prevRemaining = RolloverAdMaxPool
		}
		return prevWeekStartUnix, prevRemaining
	}
	weeksElapsed := int((curWeekStart - prevWeekStartUnix) / weekSec)
	if weeksElapsed < 1 {
		weeksElapsed = 1
	}
	if weeksElapsed > RolloverAdMaxWeeks {
		weeksElapsed = RolloverAdMaxWeeks
	}
	nextRem := prevRemaining + weeksElapsed*RolloverWeeklyAdQuota
	if nextRem > RolloverAdMaxPool {
		nextRem = RolloverAdMaxPool
	}
	return curWeekStart, nextRem
}
