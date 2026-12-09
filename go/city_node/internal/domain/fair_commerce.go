package domain

// 良心商业化与纯外观/游历体系模型（零 Pay-to-Win、永不过期通行证、绝无强制插屏广告与每日打卡逼肝）

type CosmeticCatalogItem struct {
	ItemID              string   `json:"itemId"`
	Category            string   `json:"category"` // theme | tower_skin | avatar_frame | title | banner | mvp_action | chat_bubble | emote_pack | bundle | dlc_pack | ad_free_card | journey_pass
	Name                string   `json:"name"`
	Description         string   `json:"description"`
	PriceCNY            int      `json:"priceCny"`
	OriginalPriceCNY    int      `json:"originalPriceCny,omitempty"`
	BundleDiscountPct   int      `json:"bundleDiscountPct,omitempty"`
	BundleItemIDs       []string `json:"bundleItemIds,omitempty"`
	CosmeticCoinsCost   int      `json:"cosmeticCoinsCost"`
	CombatBonus         int      `json:"combatBonus"` // 硬红线约束：全目录永久为 0，绝不卖数值
	ZeroPayToWin        bool     `json:"zeroPayToWin"`
	ApplicablePlatforms string   `json:"applicablePlatforms"` // all | pc_console | minigame_mobile
	ShareableInRoom     bool     `json:"shareableInRoom"`
	PreviewAssetID      string   `json:"previewAssetId,omitempty"`
}

type CosmeticGiftRecord struct {
	GiftID       string `json:"giftId"`
	FromPlayerID string `json:"fromPlayerId"`
	FromNickname string `json:"fromNickname"`
	ItemID       string `json:"itemId"`
	ItemName     string `json:"itemName"`
	Message      string `json:"message"`
	SentAtUnix   int64  `json:"sentAtUnix"`
	Revoked      bool   `json:"revoked,omitempty"`
}

type JourneyTier struct {
	Tier              int    `json:"tier"`
	RequiredXP        int    `json:"requiredXp"`
	FreeRewardID      string `json:"freeRewardId"`
	FreeRewardLabel   string `json:"freeRewardLabel"`
	FreeCosmeticCoins int    `json:"freeCosmeticCoins"`
	PassRewardID      string `json:"passRewardId"`
	PassRewardLabel   string `json:"passRewardLabel"`
	PassCosmeticCoins int    `json:"passCosmeticCoins"`
}

type PlayerCommerceProfile struct {
	PlayerID            string               `json:"playerId"`
	Nickname            string               `json:"nickname"`
	CosmeticCoins       int                  `json:"cosmeticCoins"`
	TotalCombatBonus    int                  `json:"totalCombatBonus"` // 硬约束永久为 0
	OwnedItems          []string             `json:"ownedItems"`
	EquippedTheme       string               `json:"equippedTheme"`
	EquippedTowerSkin   string               `json:"equippedTowerSkin"`
	EquippedFrame       string               `json:"equippedFrame"`
	EquippedTitle       string               `json:"equippedTitle"`
	EquippedBanner      string               `json:"equippedBanner"`
	EquippedMvpAction        string                `json:"equippedMvpAction,omitempty"`
	EquippedChatBubble       string                `json:"equippedChatBubble,omitempty"`
	EquippedEmotePack        string                `json:"equippedEmotePack,omitempty"`
	EquippedLandmarkSkin     string                `json:"equippedLandmarkSkin,omitempty"`
	EquippedVehicleSkin      string                `json:"equippedVehicleSkin,omitempty"`
	EquippedWeatherSkin      string                `json:"equippedWeatherSkin,omitempty"`
	EquippedFormationVfx     string                `json:"equippedFormationVfx,omitempty"`
	EquippedCursorSkin       string                `json:"equippedCursorSkin,omitempty"`
	ExtraCitySlots           int                   `json:"extraCitySlots"`
	ExtraBlueprintSlots      int                   `json:"extraBlueprintSlots"`
	ShareThemeInRoom         bool                  `json:"shareThemeInRoom"`
	AdFreeForever            bool                  `json:"adFreeForever"`
	JourneyPassOwned         bool                  `json:"journeyPassOwned"`
	JourneyXP                int                   `json:"journeyXp"`
	JourneyLevel             int                   `json:"journeyLevel"`
	ClaimedFreeTiers         []int                 `json:"claimedFreeTiers"`
	ClaimedPassTiers         []int                 `json:"claimedPassTiers"`
	ActiveJourneyBookID      string                `json:"activeJourneyBookId,omitempty"`
	JourneyBooks             []JourneyBookProgress `json:"journeyBooks,omitempty"`
	CelebrationInventory     []CelebrationStock    `json:"celebrationInventory,omitempty"`
	CelebrationWeekStartUnix int64                 `json:"celebrationWeekStartUnix"`
	CelebrationWeeklyCoins   int                   `json:"celebrationWeeklyCoins"`
	GiftsReceived            []CosmeticGiftRecord  `json:"giftsReceived,omitempty"`
	ThemeTrialItemID         string               `json:"themeTrialItemId,omitempty"`
	ThemeTrialUntilUnix      int64                `json:"themeTrialUntilUnix,omitempty"`
	SeasonTerm               int                  `json:"seasonTerm"`
	SeasonPoints             int                  `json:"seasonPoints"`
	UnlockedSeasonBadges     []string             `json:"unlockedSeasonBadges"`
	RecallTargetSeasonID     string               `json:"recallTargetSeasonId,omitempty"`
	RecallPoints             int                  `json:"recallPoints"`
	FestivalBeastWins        int                  `json:"festivalBeastWins"`
	FestivalBadgeUnlocked    bool                 `json:"festivalBadgeUnlocked"`
	RolloverAdWeekStartUnix  int64                `json:"rolloverAdWeekStartUnix"`
	RolloverAdQuotaRemaining int                  `json:"rolloverAdQuotaRemaining"`
}

type GiftCosmeticRequest struct {
	TargetPlayerID string `json:"targetPlayerId"`
	TargetNickname string `json:"targetNickname,omitempty"`
	ItemID         string `json:"itemId"`
	Message        string `json:"message,omitempty"`
}

type GiftCosmeticResponse struct {
	Ok             bool   `json:"ok"`
	Error          string `json:"error,omitempty"`
	GiftID         string `json:"giftId,omitempty"`
	ItemID         string `json:"itemId,omitempty"`
	TargetPlayerID string `json:"targetPlayerId,omitempty"`
	CombatBonus    int    `json:"combatBonus"` // 永远为 0
	Message        string `json:"message,omitempty"`
}

type QuickEmotePayload struct {
	SenderID   string `json:"senderId,omitempty"`
	SenderName string `json:"senderName,omitempty"`
	AvatarID   string `json:"avatarId,omitempty"`
	EmoteID    string `json:"emoteId"` // fortune | cheer | thunder_water | salute
	Label      string `json:"label,omitempty"`
	SentAtUnix int64  `json:"sentAtUnix,omitempty"`
}

type ProfileCommerceResponse struct {
	Ok                      bool                   `json:"ok"`
	Error                   string                 `json:"error,omitempty"`
	ZeroPayToWinGuaranteed  bool                   `json:"zeroPayToWinGuaranteed"`
	NeverExpiresPass        bool                   `json:"neverExpiresPass"`
	NoForcedInterstitialAds bool                   `json:"noForcedInterstitialAds"`
	Profile                 *PlayerCommerceProfile `json:"profile,omitempty"`
	Catalog                 []CosmeticCatalogItem  `json:"catalog,omitempty"`
	JourneyTiers            []JourneyTier          `json:"journeyTiers,omitempty"`
	JourneyBooks            []JourneyBookDef       `json:"journeyBooks,omitempty"`
	SeriesBundles           []CosmeticSeriesOffer  `json:"seriesBundles,omitempty"`
	CommercePolicy          PlatformCommercePolicy `json:"commercePolicy"`
	ActiveSeason            *ActiveSeasonState     `json:"activeSeason,omitempty"`
	AllSeasonThemes         []SeasonThemeDef       `json:"allSeasonThemes,omitempty"`
	RolloverAdMaxPool       int                    `json:"rolloverAdMaxPool"`
	RolloverAdMaxWeeks      int                    `json:"rolloverAdMaxWeeks"`
}

type EquipCosmeticRequest struct {
	Category         string `json:"category"` // theme | tower_skin | avatar_frame | title | banner | share_toggle
	ItemID           string `json:"itemId"`
	ShareThemeInRoom *bool  `json:"shareThemeInRoom,omitempty"`
}

type UnlockCommerceItemRequest struct {
	ItemID string `json:"itemId"`
	Source string `json:"source"` // cosmetic_coins | store_direct | dlc_entitlement
}

type ClaimJourneyTierRequest struct {
	BookID string `json:"bookId,omitempty"` // 缺省则操作当前在研书目（向后兼容旧客户端）
	Tier   int    `json:"tier"`
	Track  string `json:"track"` // free | pass
}

type VoluntaryRewardedAdRequest struct {
	Placement    string `json:"placement"` // blessing_reroll | cosmetic_coin_bonus | theme_trial_24h
	TargetItemID string `json:"targetItemId,omitempty"`
}

type VoluntaryRewardedAdResponse struct {
	Ok                   bool   `json:"ok"`
	Error                string `json:"error,omitempty"`
	SkippedByAdFreeCard  bool   `json:"skippedByAdFreeCard"`
	GrantedCosmeticCoins int    `json:"grantedCosmeticCoins"`
	TrialItemID            string `json:"trialItemId,omitempty"`
	TrialUntilUnix         int64  `json:"trialUntilUnix,omitempty"`
	RolloverQuotaRemaining int    `json:"rolloverQuotaRemaining"`
	RolloverQuotaMax       int    `json:"rolloverQuotaMax"`
	Message                string `json:"message,omitempty"`
}

// CityDefenseSynergy 城建布局对协同守城的真实战术联动（仅作用于协防，PvP 演武统一公平归一化）
type CityDefenseSynergy struct {
	PowerCoveragePct int                  `json:"powerCoveragePct"`
	WaterCoveragePct int                  `json:"waterCoveragePct"`
	ThunderHastePct  int                  `json:"thunderHastePct"`  // 电厂提升雷霆阵塔攻速 (0..25)
	WaterSlowPct     int                  `json:"waterSlowPct"`     // 水厂/水塔提升寒水减速时长 (0..25)
	RepairBoostPct   int                  `json:"repairBoostPct"`   // 消防署/医馆提升紧急抢修回血 (0..35)
	StartSpiritBonus int                  `json:"startSpiritBonus"` // 府衙/城主府/地标提供开局灵力 (0..60)
	MaxHpBonus       int                  `json:"maxHpBonus"`       // 城建规模提供城防耐久上限 (0..120)
	SummaryTags      []string             `json:"summaryTags"`
	RoadPath         []Coord              `json:"roadPath,omitempty"`
	LandmarkNodes    []BattleLandmarkNode `json:"landmarkNodes,omitempty"`
}

// CityMilestone 一次性城主晋升里程碑（新手自然引导，绝无每日刷新与打卡逼肝）
type CityMilestone struct {
	MilestoneID  string `json:"milestoneId"`
	Title        string `json:"title"`
	Description  string `json:"description"`
	Completed    bool   `json:"completed"`
	RewardSilver int64  `json:"rewardSilver"`
	RewardHonor  int    `json:"rewardHonor"`
}

// NeighborCharmRequest 邻城串门贴招财符轻互动
type NeighborCharmRequest struct {
	FromCityID   string `json:"fromCityId"`
	TargetCityID string `json:"targetCityId"`
	Greeting     string `json:"greeting,omitempty"`
}

type NeighborCharmResponse struct {
	Ok               bool   `json:"ok"`
	Error            string `json:"error,omitempty"`
	HonorGranted     int    `json:"honorGranted"`
	SilverBonus      int64  `json:"silverBonus"`
	JourneyXpGranted int    `json:"journeyXpGranted"`
	Message          string `json:"message,omitempty"`
}

// DefaultFairCommerceCatalog 定义全平台良心纯外观与特权目录（全项严格 0 数值加成）
func DefaultFairCommerceCatalog() []CosmeticCatalogItem {
	return []CosmeticCatalogItem{
		{
			ItemID:              "theme_classic",
			Category:            "theme",
			Name:                "青云道韵（经典主题）",
			Description:         "默认清雅道家宣纸玉石 UI 与城貌主题，全玩家免费永久拥有。",
			PriceCNY:            0,
			CosmeticCoinsCost:   0,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			ShareableInRoom:     true,
			PreviewAssetID:      "panel_main",
		},
		{
			ItemID:              "theme_spring_festival",
			Category:            "theme",
			Name:                "招财迎春（春节限定主题）",
			Description:         "融合金元宝、聚宝盆、红灯笼与祥云春联的喜庆界面主题，房主开启后可免费共享给全房联机好友观赏（0 数值加成）。",
			PriceCNY:            12,
			CosmeticCoinsCost:   240,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			ShareableInRoom:     true,
			PreviewAssetID:      "spring_panel_main",
		},
		{
			ItemID:              "tower_skin_default",
			Category:            "tower_skin",
			Name:                "玄门本源阵塔",
			Description:         "默认雷/水/火阵塔视觉外观，全玩家免费拥有。",
			PriceCNY:            0,
			CosmeticCoinsCost:   0,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			PreviewAssetID:      "def_tower_thunder",
		},
		{
			ItemID:              "tower_skin_five_thunder",
			Category:            "tower_skin",
			Name:                "五雷天师金印（纯特效皮肤）",
			Description:         "雷霆阵塔施放金紫天师雷弧特效，仅视觉升级，伤害/攻速与默认塔完全一致。",
			PriceCNY:            12,
			CosmeticCoinsCost:   220,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			PreviewAssetID:      "def_tower_thunder",
		},
		{
			ItemID:              "tower_skin_lion_fire",
			Category:            "tower_skin",
			Name:                "醒狮爆竹焚阵（纯特效皮肤）",
			Description:         "离火阵塔化作春节红绸爆竹火花特效，喜庆炫酷、零属性加成。",
			PriceCNY:            12,
			CosmeticCoinsCost:   220,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			PreviewAssetID:      "def_tower_fire",
		},
		{
			ItemID:              "frame_default",
			Category:            "avatar_frame",
			Name:                "素玉城主框",
			Description:         "默认城主身份头像框，全玩家免费拥有。",
			PriceCNY:            0,
			CosmeticCoinsCost:   0,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			PreviewAssetID:      "avatar_frame_owner",
		},
		{
			ItemID:              "frame_spring_fortune",
			Category:            "avatar_frame",
			Name:                "招财纳福金框",
			Description:         "春节铜钱红绸流苏头像框，在线城池列表与守城小队中醒目展示（0 数值）。",
			PriceCNY:            6,
			CosmeticCoinsCost:   120,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			PreviewAssetID:      "spring_avatar_frame",
		},
		{
			ItemID:              "title_cloud_mayor",
			Category:            "title",
			Name:                "称号：云间招财大执政",
			Description:         "纯展示尊贵称号，可在大区繁荣榜与联机公屏亮出身份。",
			PriceCNY:            6,
			CosmeticCoinsCost:   100,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			PreviewAssetID:      "spring_treasury_badge",
		},
		{
			ItemID:              "banner_spring_gold",
			Category:            "banner",
			Name:                "入场战旗：招财进宝旌旗",
			Description:         "守城与演武开局展示喜庆招财战旗横幅，纯视觉荣耀。",
			PriceCNY:            8,
			CosmeticCoinsCost:   160,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			PreviewAssetID:      "spring_defense_victory_banner",
		},
		{
			ItemID:              "entitlement_ad_free_forever",
			Category:            "ad_free_card",
			Name:                "永久免广告特权卡（小游戏/移动专享）",
			Description:         "一次性买断！今后所有纯自愿激励视频点（局内祝福重随、外观试穿、双倍纪念外观币）全部一键免广告直接领取。",
			PriceCNY:            18,
			CosmeticCoinsCost:   0,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "minigame_mobile",
			PreviewAssetID:      "spring_treasury_badge",
		},
		{
			ItemID:              "pass_evergreen_journey",
			Category:            "journey_pass",
			Name:                "云间游历通行证（永不过期）",
			Description:         "解锁云间游历高级纯外观轨道！绝无每日任务、绝不赛季清零，随时想玩就慢慢领完。",
			PriceCNY:            18,
			CosmeticCoinsCost:   0,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			PreviewAssetID:      "spring_panel_main",
		},
		{
			ItemID:              "dlc_spring_fest_pack",
			Category:            "dlc_pack",
			Name:                "国风新春招财扩展包（PC / 主机 DLC）",
			Description:         "专为买断制 PC/主机端打造的超值内容外观合集：一次性解锁招财迎春主题、招财头像框、招财战旗与醒狮爆竹塔效。",
			PriceCNY:            18,
			OriginalPriceCNY:    38,
			BundleDiscountPct:   52,
			BundleItemIDs:       []string{"theme_spring_festival", "frame_spring_fortune", "banner_spring_gold", "tower_skin_lion_fire"},
			CosmeticCoinsCost:   0,
			CombatBonus:         0,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "pc_console",
			ShareableInRoom:     true,
			PreviewAssetID:      "spring_login_bg",
		},
		{
			ItemID:              "mvp_spring_salute",
			Category:            "mvp_action",
			Name:                "MVP 结算动作：拱手招财礼",
			Description:         "守城或演武凯旋时展示道家 Q 版新春拱手纳福结算礼（0 数值加成）。",
			PriceCNY:            6,
			CosmeticCoinsCost:   120,
			CombatBonus:         0,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			PreviewAssetID:      "spring_defense_victory_banner",
		},
		{
			ItemID:              "bubble_spring_cloud",
			Category:            "chat_bubble",
			Name:                "聊天气泡：祥云红绸宣纸框",
			Description:         "联机公屏发言专属祥云红绸装饰气泡（0 数值加成）。",
			PriceCNY:            6,
			CosmeticCoinsCost:   100,
			CombatBonus:         0,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			PreviewAssetID:      "spring_panel_main",
		},
		{
			ItemID:              "emote_taoist_fest",
			Category:            "emote_pack",
			Name:                "联机快捷表情包：道家招财拜年组",
			Description:         "含「招财进宝」「稳住阵脚」「雷水联动」「大吉大利」4 枚联机快捷道家表情（0 数值加成）。",
			PriceCNY:            6,
			CosmeticCoinsCost:   100,
			CombatBonus:         0,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			PreviewAssetID:      "spring_treasury_badge",
		},
		{
			ItemID:              "bundle_spring_full",
			Category:            "bundle",
			Name:                "招财迎春全套外观组合包（64折优惠）",
			Description:         "明码标价立省 36%！一次性打包招财主题+金框+战旗+拱手MVP+祥云气泡+招财表情包，全项 combat_bonus=0。",
			PriceCNY:            28,
			OriginalPriceCNY:    44,
			BundleDiscountPct:   36,
			BundleItemIDs:       []string{"theme_spring_festival", "frame_spring_fortune", "banner_spring_gold", "mvp_spring_salute", "bubble_spring_cloud", "emote_taoist_fest"},
			CosmeticCoinsCost:   0,
			CombatBonus:         0,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			ShareableInRoom:     true,
			PreviewAssetID:      "spring_login_bg",
		},
		// ======== 阶段九新增：城池沙盘主舞台外观 / 战局排面 / 整理扩容 / 5期书架 / 全城同乐烟花 / Steam支持者DLC（全项 combatBonus == 0） ========
		{
			ItemID:              "landmark_fortune_hall",
			Category:            "landmark_skin",
			Name:                "奇观皮肤：聚宝财神殿",
			Description:         "将城池城主府与奇观外观焕新为红金聚宝财神殿，串门好友与演阵挑战者全屏观赏（0 数值加成）。",
			PriceCNY:            12,
			CosmeticCoinsCost:   240,
			CombatBonus:         0,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			ShareableInRoom:     true,
			PreviewAssetID:      "spring_treasury_badge",
		},
		{
			ItemID:              "vehicle_lion_parade",
			Category:            "vehicle_skin",
			Name:                "路网车马：舞狮招财花车",
			Description:         "城内路网动态巡游车队化作喜庆舞狮招财花车，全房好友共享观赏（0 数值加成）。",
			PriceCNY:            12,
			CosmeticCoinsCost:   220,
			CombatBonus:         0,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			ShareableInRoom:     true,
			PreviewAssetID:      "spring_panel_main",
		},
		{
			ItemID:              "weather_lantern_night",
			Category:            "weather_skin",
			Name:                "城貌氛围：夜市花灯夜韵",
			Description:         "为城池披上温暖祥和的花灯夜市光晕氛围，明快护眼、零战力影响。",
			PriceCNY:            12,
			CosmeticCoinsCost:   240,
			CombatBonus:         0,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			ShareableInRoom:     true,
			PreviewAssetID:      "spring_login_bg",
		},
		{
			ItemID:              "formation_vfx_bagua",
			Category:            "formation_vfx",
			Name:                "护城阵纹：八卦招财大阵",
			Description:         "守城核心脚底铺展金红太极八卦大阵纹，5 分钟战局全队全程可见（0 数值加成）。",
			PriceCNY:            12,
			CosmeticCoinsCost:   200,
			CombatBonus:         0,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			ShareableInRoom:     true,
			PreviewAssetID:      "spring_defense_victory_banner",
		},
		{
			ItemID:              "cursor_flying_sword",
			Category:            "cursor_skin",
			Name:                "联机光标：青冥御剑游标",
			Description:         "多人共建与放塔时的同屏联机光标化作青冥飞剑拖尾（0 数值加成）。",
			PriceCNY:            6,
			CosmeticCoinsCost:   120,
			CombatBonus:         0,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			PreviewAssetID:      "def_tower_thunder",
		},
		{
			ItemID:              "slot_city_deed",
			Category:            "slot_expand",
			Name:                "城池地契扩容（+1 座城池存档）",
			Description:         "免费含 2 座城池，使用地契最多扩至 6 座城池（江南水乡/招财年味/迷宫城随心开，0 战力加成）。",
			PriceCNY:            6,
			CosmeticCoinsCost:   160,
			CombatBonus:         0,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			PreviewAssetID:      "panel_main",
		},
		{
			ItemID:              "slot_blueprint_preset",
			Category:            "slot_expand",
			Name:                "城防蓝图预设位（+2 方案）",
			Description:         "免费含 2 套蓝图方案，可扩至 6 套方便随时切换演阵思路（0 数值加成）。",
			PriceCNY:            6,
			CosmeticCoinsCost:   140,
			CombatBonus:         0,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			PreviewAssetID:      "panel_main",
		},
		{
			ItemID:              "pass_book_thunder_trial",
			Category:            "journey_pass",
			Name:                "游历手记·卷二：紫霄雷劫（永不过期）",
			Description:         "解锁卷二高级纯外观轨（御剑光标+五雷金印+八卦大阵纹），永不下架随时切换在研！",
			PriceCNY:            18,
			CosmeticCoinsCost:   0,
			CombatBonus:         0,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			PreviewAssetID:      "def_tower_thunder",
		},
		{
			ItemID:              "pass_book_frost_river",
			Category:            "journey_pass",
			Name:                "游历手记·卷三：寒江玄水（永不过期）",
			Description:         "解锁卷三高级纯外观轨（祥云气泡+表情+MVP动作+夜市花灯城貌），永不赛季清零！",
			PriceCNY:            18,
			CosmeticCoinsCost:   0,
			CombatBonus:         0,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			PreviewAssetID:      "def_tower_water",
		},
		{
			ItemID:              "pass_book_crimson_forge",
			Category:            "journey_pass",
			Name:                "游历手记·卷四：丹火炼城（永不过期）",
			Description:         "解锁卷四高级纯外观轨（舞狮花车+聚宝财神殿+醒狮爆竹塔效），0 数值加成！",
			PriceCNY:            18,
			CosmeticCoinsCost:   0,
			CombatBonus:         0,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			PreviewAssetID:      "def_tower_fire",
		},
		{
			ItemID:              "pass_book_wuxing_harmony",
			Category:            "journey_pass",
			Name:                "游历手记·卷五：五行归元（永不过期）",
			Description:         "解锁卷五典藏外观轨（阵纹+花灯+财神殿+240纪念币），永久可随时切换积点！",
			PriceCNY:            18,
			CosmeticCoinsCost:   0,
			CombatBonus:         0,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			PreviewAssetID:      "spring_panel_main",
		},
		{
			ItemID:              "celebrate_lantern",
			Category:            "celebration",
			Name:                "全城同乐：孔明招财灵灯",
			Description:         "在自己或好友城池放飞灵灯登报同庆，在场城主可沾喜气领 200 两与 15 纪念币（周封顶防蹲点，0 数值）。",
			PriceCNY:            2,
			CosmeticCoinsCost:   40,
			CombatBonus:         0,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			ShareableInRoom:     true,
			PreviewAssetID:      "spring_treasury_badge",
		},
		{
			ItemID:              "celebrate_firework",
			Category:            "celebration",
			Name:                "全城同乐：迎春庆功烟花",
			Description:         "在城池燃放全城烟花并登《云间日报》头版，在场好友可领 380 两与 30 纪念币（周封顶 300 币，0 数值）。",
			PriceCNY:            6,
			CosmeticCoinsCost:   100,
			CombatBonus:         0,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			ShareableInRoom:     true,
			PreviewAssetID:      "spring_defense_victory_banner",
		},
		{
			ItemID:              "celebrate_tea_feast",
			Category:            "celebration",
			Name:                "全城同乐：仙茶招财流水席",
			Description:         "摆下仙茶流水席邀全区城主沾喜气（每人限领 1 次 500 两与 40 纪念币，周封顶防上班，0 数值）。",
			PriceCNY:            8,
			CosmeticCoinsCost:   140,
			CombatBonus:         0,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "all",
			ShareableInRoom:     true,
			PreviewAssetID:      "spring_panel_main",
		},
		{
			ItemID:              "dlc_founder_mayor",
			Category:            "dlc_pack",
			Name:                "开山城主创始支持者典藏包（PC / 主机 DLC）",
			Description:         "Steam/桌面端透明支持者包：含全套沙盘外观（主题+财神殿+舞狮花车+花灯氛围+八卦阵纹+御剑光标）+ 额外 2 张城池地契（0 战力加成）。",
			PriceCNY:            48,
			OriginalPriceCNY:    78,
			BundleDiscountPct:   38,
			BundleItemIDs:       []string{"theme_spring_festival", "landmark_fortune_hall", "vehicle_lion_parade", "weather_lantern_night", "formation_vfx_bagua", "cursor_flying_sword"},
			CosmeticCoinsCost:   0,
			CombatBonus:         0,
			ZeroPayToWin:        true,
			ApplicablePlatforms: "pc_console",
			ShareableInRoom:     true,
			PreviewAssetID:      "spring_login_bg",
		},
	}
}

// DefaultEvergreenJourneyTiers 定义卷一 6 阶永不过期游历轨道（零每日打卡，第 6 阶改发纪念币不再送穿主推春节主题）
func DefaultEvergreenJourneyTiers() []JourneyTier {
	return []JourneyTier{
		{Tier: 1, RequiredXP: 50, FreeRewardID: "coins_60", FreeRewardLabel: "福禄纪念币 ×60", FreeCosmeticCoins: 60, PassRewardID: "frame_spring_fortune", PassRewardLabel: "招财纳福金框", PassCosmeticCoins: 40},
		{Tier: 2, RequiredXP: 120, FreeRewardID: "coins_80", FreeRewardLabel: "福禄纪念币 ×80", FreeCosmeticCoins: 80, PassRewardID: "title_cloud_mayor", PassRewardLabel: "称号：云间招财大执政", PassCosmeticCoins: 60},
		{Tier: 3, RequiredXP: 220, FreeRewardID: "coins_100", FreeRewardLabel: "福禄纪念币 ×100", FreeCosmeticCoins: 100, PassRewardID: "banner_spring_gold", PassRewardLabel: "招财进宝入场战旗", PassCosmeticCoins: 60},
		{Tier: 4, RequiredXP: 340, FreeRewardID: "coins_120", FreeRewardLabel: "福禄纪念币 ×120", FreeCosmeticCoins: 120, PassRewardID: "tower_skin_five_thunder", PassRewardLabel: "五雷天师金印塔效", PassCosmeticCoins: 80},
		{Tier: 5, RequiredXP: 480, FreeRewardID: "coins_150", FreeRewardLabel: "福禄纪念币 ×150", FreeCosmeticCoins: 150, PassRewardID: "tower_skin_lion_fire", PassRewardLabel: "醒狮爆竹焚阵塔效", PassCosmeticCoins: 80},
		{Tier: 6, RequiredXP: 650, FreeRewardID: "coins_200", FreeRewardLabel: "青云招财印记 + 福禄纪念币 ×200", FreeCosmeticCoins: 200, PassRewardID: "landmark_fortune_hall", PassRewardLabel: "奇观皮肤：聚宝财神殿 + 200 币", PassCosmeticCoins: 200},
	}
}

func LookupCatalogItem(itemID string) (CosmeticCatalogItem, bool) {
	for _, it := range DefaultFairCommerceCatalog() {
		if it.ItemID == itemID {
			return it, true
		}
	}
	return CosmeticCatalogItem{}, false
}
