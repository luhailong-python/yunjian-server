package domain

import (
	"sort"
	"strings"
	"time"
)

// 阶段九商业化 V2 + 实体城建阵眼 + 全城同乐 + 千城演阵坊领域模型
// 全项强制零数值加成（CombatBonus == 0, ZeroPayToWin == true）、零每日打卡、零强制插屏广告，扁平 JSON 100% 兼容 Unity JsonUtility。

const (
	BaseFreeCitySlots          = 2
	MaxExtraCitySlots          = 4 // 最多扩至 6 座城池
	BaseFreeBlueprintSlots     = 2
	MaxExtraBlueprintSlots     = 4 // 最多扩至 6 套城防蓝图预设
	CelebrationWeeklyCoinCap   = 300
	CelebrationMaxPerCity      = 5
	CelebrationDurationSeconds = 120
)

// BattleLandmarkNode 城池实体地标阵眼节点（由 CityActor 从真实电厂/水厂/市政地标提取并传入守城战服）
type BattleLandmarkNode struct {
	Kind  string `json:"kind"` // power | water | civic
	X     int    `json:"x"`
	Y     int    `json:"y"`
	Label string `json:"label"`
}

// JourneyBookDef 永不绝版游历书架单本书定义（对标 xuanming B1-2，每本 6 阶、永不下架、0 数值）
type JourneyBookDef struct {
	BookID         string        `json:"bookId"`
	SeasonID       string        `json:"seasonId"`
	Title          string        `json:"title"`
	PassItemID     string        `json:"passItemId"`
	PriceCNY       int           `json:"priceCny"`
	HighlightLabel string        `json:"highlightLabel"`
	Description    string        `json:"description"`
	MaxXP          int           `json:"maxXp"`
	CombatBonus    int           `json:"combatBonus"` // 恒为 0
	Tiers          []JourneyTier `json:"tiers"`
}

// JourneyBookProgress 玩家单本游历书的独立永久进度（同一时刻仅向 activeJourneyBookId 加经验，满级自动顺延）
type JourneyBookProgress struct {
	BookID           string `json:"bookId"`
	XP               int    `json:"xp"`
	Level            int    `json:"level"`
	PassOwned        bool   `json:"passOwned"`
	ClaimedFreeTiers []int  `json:"claimedFreeTiers"`
	ClaimedPassTiers []int  `json:"claimedPassTiers"`
}

type SelectJourneyBookRequest struct {
	BookID string `json:"bookId"`
}

// CosmeticSeriesDef Steam 式按缺口 8.5 折动态补齐包系列定义（对标 xuanming B1-4）
type CosmeticSeriesDef struct {
	SeriesID    string   `json:"seriesId"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	DiscountPct int      `json:"discountPct"` // 15 表示 8.5 折
	ItemIDs     []string `json:"itemIds"`
}

// CosmeticSeriesOffer 服务端实时按玩家未拥有缺口计算的动态补齐报价
type CosmeticSeriesOffer struct {
	SeriesID         string   `json:"seriesId"`
	Name             string   `json:"name"`
	Description      string   `json:"description"`
	DiscountPct      int      `json:"discountPct"`
	TotalCount       int      `json:"totalCount"`
	OwnedCount       int      `json:"ownedCount"`
	MissingItemIDs   []string `json:"missingItemIds"`
	OriginalPriceCNY int      `json:"originalPriceCny"`
	DiscountPriceCNY int      `json:"discountPriceCny"`
	Completed        bool     `json:"completed"`
	CombatBonus      int      `json:"combatBonus"` // 恒为 0
}

type BuySeriesBundleRequest struct {
	SeriesID           string   `json:"seriesId"`
	ExpectedMissingIDs []string `json:"expectedMissingIds"`
	ExpectedPriceCNY   int      `json:"expectedPriceCny"`
	Source             string   `json:"source,omitempty"` // store_direct | cosmetic_coins
}

// PlatformCommercePolicy 渠道合规可见位（对标 xuanming M-8：无版号小游戏物理关闭全部真钱与赠礼入口）
type PlatformCommercePolicy struct {
	Platform                string `json:"platform"`
	DirectStoreEnabled      bool   `json:"directStoreEnabled"`
	GiftEnabled             bool   `json:"giftEnabled"`
	DlcEnabled              bool   `json:"dlcEnabled"`
	VoluntaryAdEnabled      bool   `json:"voluntaryAdEnabled"`
	ZeroPayToWinGuaranteed  bool   `json:"zeroPayToWinGuaranteed"`
	NoForcedInterstitialAds bool   `json:"noForcedInterstitialAds"`
	PolicySummary           string `json:"policySummary"`
}

// CelebrationStock 玩家背包内「全城同乐」社交耗材库存（扁平结构体兼容 Unity JsonUtility）
type CelebrationStock struct {
	ItemID string `json:"itemId"`
	Count  int    `json:"count"`
}

// CityCelebrationEvent 主城「全城同乐」气氛演出事件（灵灯 / 迎春烟花 / 仙茶流水席）
type CityCelebrationEvent struct {
	EventID       string `json:"eventId"`
	CityID        string `json:"cityId"`
	CityName      string `json:"cityName"`
	HostPlayerID  string `json:"hostPlayerId"`
	HostName      string `json:"hostName"`
	ItemID        string `json:"itemId"`
	Label         string `json:"label"`
	Greeting      string `json:"greeting"`
	SilverReward  int64  `json:"silverReward"`
	CoinReward    int    `json:"coinReward"`
	CreatedAtUnix int64  `json:"createdAtUnix"`
	ExpiresAtUnix int64  `json:"expiresAtUnix"`
	ClaimedCount  int    `json:"claimedCount"`
}

type CastCelebrationRequest struct {
	CityID   string `json:"cityId"`
	ItemID   string `json:"itemId"` // celebrate_lantern | celebrate_firework | celebrate_tea_feast
	Greeting string `json:"greeting,omitempty"`
}

type CastCelebrationResponse struct {
	Ok      bool                  `json:"ok"`
	Error   string                `json:"error,omitempty"`
	Event   *CityCelebrationEvent `json:"event,omitempty"`
	Message string                `json:"message,omitempty"`
}

type ClaimCelebrationRequest struct {
	EventID string `json:"eventId"`
	CityID  string `json:"cityId,omitempty"`
}

type ClaimCelebrationResponse struct {
	Ok                bool   `json:"ok"`
	Error             string `json:"error,omitempty"`
	SilverGranted     int64  `json:"silverGranted"`
	CoinsGranted      int    `json:"coinsGranted"`
	WeeklyCoinsUsed   int    `json:"weeklyCoinsUsed"`
	WeeklyCoinsCap    int    `json:"weeklyCoinsCap"`
	Message           string `json:"message,omitempty"`
}

type ListCelebrationsResponse struct {
	Ok     bool                   `json:"ok"`
	Events []CityCelebrationEvent `json:"events"`
}

type RevokeGiftRequest struct {
	TargetPlayerID string `json:"targetPlayerId"`
	GiftID         string `json:"giftId"`
	Reason         string `json:"reason,omitempty"`
}

type RevokeGiftResponse struct {
	Ok             bool   `json:"ok"`
	Error          string `json:"error,omitempty"`
	GiftID         string `json:"giftId,omitempty"`
	RevokedItemID  string `json:"revokedItemId,omitempty"`
	TargetPlayerID string `json:"targetPlayerId,omitempty"`
	Message        string `json:"message,omitempty"`
}

// CityDefensePuzzle 「千城演阵坊」UGC 城防考题（自证可解 + 6 位码挑战 + 展示题主城貌外观）
type CityDefensePuzzle struct {
	PuzzleID        string               `json:"puzzleId"`
	ShareCode       string               `json:"shareCode"`
	Title           string               `json:"title"`
	Description     string               `json:"description,omitempty"`
	AuthorID        string               `json:"authorId"`
	AuthorName      string               `json:"authorName"`
	CityID          string               `json:"cityId"`
	CityName        string               `json:"cityName"`
	Status          string               `json:"status"` // draft | published
	SharedThemeID   string               `json:"sharedThemeId,omitempty"`
	LandmarkSkinID  string               `json:"landmarkSkinId,omitempty"`
	VehicleSkinID   string               `json:"vehicleSkinId,omitempty"`
	FormationVfxID  string               `json:"formationVfxId,omitempty"`
	GridWidth       int                  `json:"gridWidth"`
	GridHeight      int                  `json:"gridHeight"`
	RoadPath        []Coord              `json:"roadPath"`
	Landmarks       []BattleLandmarkNode `json:"landmarks"`
	StartSpirit     int                  `json:"startSpirit"`
	MaxWaves        int                  `json:"maxWaves"`
	ClearCount      int                  `json:"clearCount"`
	LikeCount       int                  `json:"likeCount"`
	BestSpiritSpent int                  `json:"bestSpiritSpent"`
	BestHolderName  string               `json:"bestHolderName,omitempty"`
	CreatedAtUnix   int64                `json:"createdAtUnix"`
	PublishedAtUnix int64                `json:"publishedAtUnix,omitempty"`
}

type CreatePuzzleRequest struct {
	CityID      string `json:"cityId"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	StartSpirit int    `json:"startSpirit,omitempty"`
}

type CreatePuzzleResponse struct {
	Ok      bool               `json:"ok"`
	Error   string             `json:"error,omitempty"`
	Puzzle  *CityDefensePuzzle `json:"puzzle,omitempty"`
	Message string             `json:"message,omitempty"`
}

type ListPuzzlesResponse struct {
	Ok      bool                `json:"ok"`
	Error   string              `json:"error,omitempty"`
	Puzzles []CityDefensePuzzle `json:"puzzles"`
}

type LikePuzzleRequest struct {
	PuzzleID string `json:"puzzleId"`
}

type LikePuzzleResponse struct {
	Ok        bool   `json:"ok"`
	Error     string `json:"error,omitempty"`
	PuzzleID  string `json:"puzzleId,omitempty"`
	LikeCount int    `json:"likeCount"`
	Message   string `json:"message,omitempty"`
}

// CelebrationSpec 定义「全城同乐」3 档社交气氛耗材规格
type CelebrationSpec struct {
	ItemID       string
	Label        string
	SilverReward int64
	CoinReward   int
}

func LookupCelebrationSpec(itemID string) (CelebrationSpec, bool) {
	switch strings.TrimSpace(itemID) {
	case "celebrate_lantern":
		return CelebrationSpec{ItemID: "celebrate_lantern", Label: "孔明招财灵灯", SilverReward: 200, CoinReward: 15}, true
	case "celebrate_firework":
		return CelebrationSpec{ItemID: "celebrate_firework", Label: "全城迎春烟花", SilverReward: 380, CoinReward: 30}, true
	case "celebrate_tea_feast":
		return CelebrationSpec{ItemID: "celebrate_tea_feast", Label: "仙茶招财流水席", SilverReward: 500, CoinReward: 40}, true
	default:
		return CelebrationSpec{}, false
	}
}

// DefaultJourneyBooks 定义 5 本永不绝版游历书架（对齐 5 季主题池，每本 ¥18 永不过期，绝不把商城主推主题免费送穿）
func DefaultJourneyBooks() []JourneyBookDef {
	return []JourneyBookDef{
		{
			BookID:         "book_spring_fortune",
			SeasonID:       "season_spring_fortune",
			Title:          "卷一 · 新春招财游历",
			PassItemID:     "pass_evergreen_journey",
			PriceCNY:       18,
			HighlightLabel: "招财金框 + 战旗 + 五雷/醒狮塔效 + 200 纪念币",
			Description:    "永不下架！建城/商贸/驰援/守城自然累积 650 经验领满，绝无每日任务与赛季清零。",
			MaxXP:          650,
			CombatBonus:    0,
			Tiers:          DefaultEvergreenJourneyTiers(),
		},
		{
			BookID:         "book_thunder_trial",
			SeasonID:       "season_thunder_trial",
			Title:          "卷二 · 紫霄雷劫游历",
			PassItemID:     "pass_book_thunder_trial",
			PriceCNY:       18,
			HighlightLabel: "青冥御剑光标 + 五雷天师金印 + 八卦大阵纹",
			Description:    "紫霄雷法专题永久手记，随时免费切换在研，已攒进度永久保留。",
			MaxXP:          650,
			CombatBonus:    0,
			Tiers: []JourneyTier{
				{Tier: 1, RequiredXP: 50, FreeRewardID: "coins_60", FreeRewardLabel: "福禄纪念币 ×60", FreeCosmeticCoins: 60, PassRewardID: "cursor_flying_sword", PassRewardLabel: "联机光标：青冥御剑", PassCosmeticCoins: 40},
				{Tier: 2, RequiredXP: 120, FreeRewardID: "coins_80", FreeRewardLabel: "福禄纪念币 ×80", FreeCosmeticCoins: 80, PassRewardID: "celebrate_lantern", PassRewardLabel: "孔明灵灯 ×2 + 60 币", PassCosmeticCoins: 60},
				{Tier: 3, RequiredXP: 220, FreeRewardID: "coins_100", FreeRewardLabel: "福禄纪念币 ×100", FreeCosmeticCoins: 100, PassRewardID: "tower_skin_five_thunder", PassRewardLabel: "五雷天师金印塔效", PassCosmeticCoins: 60},
				{Tier: 4, RequiredXP: 340, FreeRewardID: "coins_120", FreeRewardLabel: "福禄纪念币 ×120", FreeCosmeticCoins: 120, PassRewardID: "celebrate_firework", PassRewardLabel: "全城迎春烟花 + 80 币", PassCosmeticCoins: 80},
				{Tier: 5, RequiredXP: 480, FreeRewardID: "coins_150", FreeRewardLabel: "福禄纪念币 ×150", FreeCosmeticCoins: 150, PassRewardID: "formation_vfx_bagua", PassRewardLabel: "护城阵纹：八卦招财大阵", PassCosmeticCoins: 80},
				{Tier: 6, RequiredXP: 650, FreeRewardID: "coins_200", FreeRewardLabel: "紫霄雷韵印记 + 纪念币 ×200", FreeCosmeticCoins: 200, PassRewardID: "coins_220", PassRewardLabel: "紫霄典藏纪念币 ×220", PassCosmeticCoins: 220},
			},
		},
		{
			BookID:         "book_frost_river",
			SeasonID:       "season_frost_river",
			Title:          "卷三 · 寒江玄水游历",
			PassItemID:     "pass_book_frost_river",
			PriceCNY:       18,
			HighlightLabel: "夜市花灯城貌 + 祥云聊天气泡 + 仙茶席",
			Description:    "寒江水脉专题永久手记，无时间限制、零打卡焦虑。",
			MaxXP:          650,
			CombatBonus:    0,
			Tiers: []JourneyTier{
				{Tier: 1, RequiredXP: 50, FreeRewardID: "coins_60", FreeRewardLabel: "福禄纪念币 ×60", FreeCosmeticCoins: 60, PassRewardID: "bubble_spring_cloud", PassRewardLabel: "祥云红绸聊天气泡", PassCosmeticCoins: 40},
				{Tier: 2, RequiredXP: 120, FreeRewardID: "coins_80", FreeRewardLabel: "福禄纪念币 ×80", FreeCosmeticCoins: 80, PassRewardID: "emote_taoist_fest", PassRewardLabel: "道家招财拜年表情包", PassCosmeticCoins: 60},
				{Tier: 3, RequiredXP: 220, FreeRewardID: "coins_100", FreeRewardLabel: "福禄纪念币 ×100", FreeCosmeticCoins: 100, PassRewardID: "mvp_spring_salute", PassRewardLabel: "拱手招财 MVP 动作", PassCosmeticCoins: 60},
				{Tier: 4, RequiredXP: 340, FreeRewardID: "coins_120", FreeRewardLabel: "福禄纪念币 ×120", FreeCosmeticCoins: 120, PassRewardID: "celebrate_tea_feast", PassRewardLabel: "仙茶招财流水席 + 80 币", PassCosmeticCoins: 80},
				{Tier: 5, RequiredXP: 480, FreeRewardID: "coins_150", FreeRewardLabel: "福禄纪念币 ×150", FreeCosmeticCoins: 150, PassRewardID: "weather_lantern_night", PassRewardLabel: "城貌氛围：夜市花灯夜韵", PassCosmeticCoins: 80},
				{Tier: 6, RequiredXP: 650, FreeRewardID: "coins_200", FreeRewardLabel: "寒江安澜印记 + 纪念币 ×200", FreeCosmeticCoins: 200, PassRewardID: "coins_220", PassRewardLabel: "寒江典藏纪念币 ×220", PassCosmeticCoins: 220},
			},
		},
		{
			BookID:         "book_crimson_forge",
			SeasonID:       "season_crimson_forge",
			Title:          "卷四 · 丹火炼城游历",
			PassItemID:     "pass_book_crimson_forge",
			PriceCNY:       18,
			HighlightLabel: "舞狮招财花车 + 聚宝财神殿奇观 + 醒狮塔效",
			Description:    "城池沙盘与车马专题永久手记，0 数值加成、全房共享观赏。",
			MaxXP:          650,
			CombatBonus:    0,
			Tiers: []JourneyTier{
				{Tier: 1, RequiredXP: 50, FreeRewardID: "coins_60", FreeRewardLabel: "福禄纪念币 ×60", FreeCosmeticCoins: 60, PassRewardID: "celebrate_lantern", PassRewardLabel: "孔明灵灯 + 60 币", PassCosmeticCoins: 60},
				{Tier: 2, RequiredXP: 120, FreeRewardID: "coins_80", FreeRewardLabel: "福禄纪念币 ×80", FreeCosmeticCoins: 80, PassRewardID: "tower_skin_lion_fire", PassRewardLabel: "醒狮爆竹焚阵塔效", PassCosmeticCoins: 60},
				{Tier: 3, RequiredXP: 220, FreeRewardID: "coins_100", FreeRewardLabel: "福禄纪念币 ×100", FreeCosmeticCoins: 100, PassRewardID: "vehicle_lion_parade", PassRewardLabel: "路网车马：舞狮招财花车", PassCosmeticCoins: 60},
				{Tier: 4, RequiredXP: 340, FreeRewardID: "coins_120", FreeRewardLabel: "福禄纪念币 ×120", FreeCosmeticCoins: 120, PassRewardID: "celebrate_firework", PassRewardLabel: "全城迎春烟花 + 80 币", PassCosmeticCoins: 80},
				{Tier: 5, RequiredXP: 480, FreeRewardID: "coins_150", FreeRewardLabel: "福禄纪念币 ×150", FreeCosmeticCoins: 150, PassRewardID: "landmark_fortune_hall", PassRewardLabel: "奇观皮肤：聚宝财神殿", PassCosmeticCoins: 80},
				{Tier: 6, RequiredXP: 650, FreeRewardID: "coins_200", FreeRewardLabel: "丹火炼城印记 + 纪念币 ×200", FreeCosmeticCoins: 200, PassRewardID: "coins_220", PassRewardLabel: "丹火典藏纪念币 ×220", PassCosmeticCoins: 220},
			},
		},
		{
			BookID:         "book_wuxing_harmony",
			SeasonID:       "season_wuxing_harmony",
			Title:          "卷五 · 五行归元游历",
			PassItemID:     "pass_book_wuxing_harmony",
			PriceCNY:       18,
			HighlightLabel: "八卦大阵纹 + 夜市花灯 + 聚宝财神殿 + 240 币",
			Description:    "五行归元收官典藏手记，随时切换在研，永不下架。",
			MaxXP:          650,
			CombatBonus:    0,
			Tiers: []JourneyTier{
				{Tier: 1, RequiredXP: 50, FreeRewardID: "coins_60", FreeRewardLabel: "福禄纪念币 ×60", FreeCosmeticCoins: 60, PassRewardID: "cursor_flying_sword", PassRewardLabel: "联机光标：青冥御剑", PassCosmeticCoins: 50},
				{Tier: 2, RequiredXP: 120, FreeRewardID: "coins_80", FreeRewardLabel: "福禄纪念币 ×80", FreeCosmeticCoins: 80, PassRewardID: "banner_spring_gold", PassRewardLabel: "招财进宝入场战旗", PassCosmeticCoins: 60},
				{Tier: 3, RequiredXP: 220, FreeRewardID: "coins_100", FreeRewardLabel: "福禄纪念币 ×100", FreeCosmeticCoins: 100, PassRewardID: "formation_vfx_bagua", PassRewardLabel: "护城阵纹：八卦招财大阵", PassCosmeticCoins: 60},
				{Tier: 4, RequiredXP: 340, FreeRewardID: "coins_120", FreeRewardLabel: "福禄纪念币 ×120", FreeCosmeticCoins: 120, PassRewardID: "weather_lantern_night", PassRewardLabel: "城貌氛围：夜市花灯夜韵", PassCosmeticCoins: 80},
				{Tier: 5, RequiredXP: 480, FreeRewardID: "coins_150", FreeRewardLabel: "福禄纪念币 ×150", FreeCosmeticCoins: 150, PassRewardID: "landmark_fortune_hall", PassRewardLabel: "奇观皮肤：聚宝财神殿", PassCosmeticCoins: 80},
				{Tier: 6, RequiredXP: 650, FreeRewardID: "coins_200", FreeRewardLabel: "太极归元印记 + 纪念币 ×200", FreeCosmeticCoins: 200, PassRewardID: "coins_240", PassRewardLabel: "归元典藏纪念币 ×240", PassCosmeticCoins: 240},
			},
		},
	}
}

func LookupJourneyBook(bookID string) (JourneyBookDef, bool) {
	id := strings.TrimSpace(bookID)
	for _, b := range DefaultJourneyBooks() {
		if b.BookID == id || b.PassItemID == id {
			return b, true
		}
	}
	return JourneyBookDef{}, false
}

// DefaultCosmeticSeries 定义 Steam 式动态 8.5 折补齐系列（已拥有自动扣减，差 1 件亦享 8.5 折）
func DefaultCosmeticSeries() []CosmeticSeriesDef {
	return []CosmeticSeriesDef{
		{
			SeriesID:    "series_spring_city_sandbox",
			Name:        "招财仙城沙盘雅集（8.5折按缺口补齐）",
			Description: "集齐招财迎春主题、聚宝财神殿奇观、舞狮招财花车与夜市花灯氛围，已拥有项自动扣减！",
			DiscountPct: 15,
			ItemIDs:     []string{"theme_spring_festival", "landmark_fortune_hall", "vehicle_lion_parade", "weather_lantern_night"},
		},
		{
			SeriesID:    "series_taoist_battle_showcase",
			Name:        "玄门护城排面套装（8.5折按缺口补齐）",
			Description: "集齐五雷天师塔效、醒狮爆竹塔效、八卦招财大阵纹与青冥御剑光标，全项 combat_bonus=0！",
			DiscountPct: 15,
			ItemIDs:     []string{"tower_skin_five_thunder", "tower_skin_lion_fire", "formation_vfx_bagua", "cursor_flying_sword"},
		},
	}
}

func ComputeSeriesOffer(def CosmeticSeriesDef, owned []string) CosmeticSeriesOffer {
	ownedSet := make(map[string]bool, len(owned))
	for _, id := range owned {
		ownedSet[id] = true
	}
	missing := make([]string, 0, len(def.ItemIDs))
	origPrice := 0
	for _, id := range def.ItemIDs {
		if ownedSet[id] {
			continue
		}
		if item, ok := LookupCatalogItem(id); ok {
			missing = append(missing, id)
			origPrice += item.PriceCNY
		}
	}
	sort.Strings(missing)
	discPrice := 0
	if origPrice > 0 {
		keepPct := 100 - def.DiscountPct
		if keepPct < 50 {
			keepPct = 50
		}
		// 整数向上取整，杜绝低价项折成 0 元漏洞
		discPrice = (origPrice*keepPct + 99) / 100
		if discPrice < 1 {
			discPrice = 1
		}
	}
	return CosmeticSeriesOffer{
		SeriesID:         def.SeriesID,
		Name:             def.Name,
		Description:      def.Description,
		DiscountPct:      def.DiscountPct,
		TotalCount:       len(def.ItemIDs),
		OwnedCount:       len(def.ItemIDs) - len(missing),
		MissingItemIDs:   missing,
		OriginalPriceCNY: origPrice,
		DiscountPriceCNY: discPrice,
		Completed:        len(missing) == 0,
		CombatBonus:      0,
	}
}

func BuildAllSeriesOffers(owned []string) []CosmeticSeriesOffer {
	defs := DefaultCosmeticSeries()
	out := make([]CosmeticSeriesOffer, 0, len(defs))
	for _, d := range defs {
		out = append(out, ComputeSeriesOffer(d, owned))
	}
	return out
}

// ResolveCommercePolicy 按运行渠道返回权威商业化可见策略（无版号小游戏物理关闭全部真钱与赠礼入口）
func ResolveCommercePolicy(platform string) PlatformCommercePolicy {
	p := strings.ToLower(strings.TrimSpace(platform))
	switch {
	case strings.Contains(p, "iaa_only") || strings.Contains(p, "no_isbn"):
		return PlatformCommercePolicy{
			Platform:                platform,
			DirectStoreEnabled:      false,
			GiftEnabled:             false,
			DlcEnabled:              false,
			VoluntaryAdEnabled:      true,
			ZeroPayToWinGuaranteed:  true,
			NoForcedInterstitialAds: true,
			PolicySummary:           "国内无版号纯 IAA 合规模式：已物理隐藏真钱直购与赠礼入口，仅保留零插屏自愿激励与免费外观币。",
		}
	case strings.Contains(p, "wechat") || strings.Contains(p, "douyin") || strings.Contains(p, "kuaishou") || strings.Contains(p, "webgl") || strings.Contains(p, "minigame"):
		return PlatformCommercePolicy{
			Platform:                platform,
			DirectStoreEnabled:      true,
			GiftEnabled:             true,
			DlcEnabled:              false,
			VoluntaryAdEnabled:      true,
			ZeroPayToWinGuaranteed:  true,
			NoForcedInterstitialAds: true,
			PolicySummary:           "小游戏与网页端：零强制插屏、3周滚存纯自愿激励视频 + 永久免广告卡 + 0数值纯外观直购。",
		}
	case strings.Contains(p, "steam") || strings.Contains(p, "windows") || strings.Contains(p, "mac") || strings.Contains(p, "pc") || strings.Contains(p, "switch") || strings.Contains(p, "ps5") || strings.Contains(p, "xbox"):
		return PlatformCommercePolicy{
			Platform:                platform,
			DirectStoreEnabled:      true,
			GiftEnabled:             true,
			DlcEnabled:              true,
			VoluntaryAdEnabled:      false,
			ZeroPayToWinGuaranteed:  true,
			NoForcedInterstitialAds: true,
			PolicySummary:           "PC / 主机买断制：零广告、透明支持者 DLC 与 5 期永不绝版游历书架，全项 combat_bonus=0。",
		}
	default:
		return PlatformCommercePolicy{
			Platform:                platform,
			DirectStoreEnabled:      true,
			GiftEnabled:             true,
			DlcEnabled:              true,
			VoluntaryAdEnabled:      true,
			ZeroPayToWinGuaranteed:  true,
			NoForcedInterstitialAds: true,
			PolicySummary:           "全平台良心模式：0数值外观直购、5期永不绝版书架、全城同乐烟花与零插屏广告。",
		}
	}
}

// ResolveCelebrationWeekStart 计算 UTC+8 周一 05:00 周起始戳（与 3 周滚存池同源，防每日打卡清零与时钟回拨）
func ResolveCelebrationWeekStart(prevWeekStart int64, prevCoins int, now time.Time) (int64, int) {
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
	if prevWeekStart <= 0 {
		return curWeekStart, 0
	}
	if curWeekStart <= prevWeekStart {
		// 同一周或时钟回拨：保留原周已领数，绝不归零放水
		if prevCoins < 0 {
			prevCoins = 0
		}
		if prevCoins > CelebrationWeeklyCoinCap {
			prevCoins = CelebrationWeeklyCoinCap
		}
		return prevWeekStart, prevCoins
	}
	return curWeekStart, 0
}
