package actor

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"city_node/internal/domain"
)

type profileMsg interface {
	isProfileMsg()
}

type pMsgGet struct {
	playerID string
	nickname string
	reply    chan domain.PlayerCommerceProfile
}
type pMsgEquip struct {
	playerID string
	nickname string
	req      domain.EquipCosmeticRequest
	reply    chan domain.ProfileCommerceResponse
}
type pMsgUnlock struct {
	playerID string
	nickname string
	req      domain.UnlockCommerceItemRequest
	reply    chan domain.ProfileCommerceResponse
}
type pMsgGrantXP struct {
	playerID string
	nickname string
	xp       int
	coins    int
	done     chan struct{}
}
type pMsgClaimTier struct {
	playerID string
	nickname string
	req      domain.ClaimJourneyTierRequest
	reply    chan domain.ProfileCommerceResponse
}
type pMsgRewardedAd struct {
	playerID string
	nickname string
	req      domain.VoluntaryRewardedAdRequest
	reply    chan domain.VoluntaryRewardedAdResponse
}
type pMsgGift struct {
	senderID   string
	senderName string
	req        domain.GiftCosmeticRequest
	reply      chan domain.GiftCosmeticResponse
}
type pMsgBattleProgress struct {
	playerID string
	nickname string
	mode     string
	victory  bool
	done     chan struct{}
}
type pMsgSetRecall struct {
	playerID       string
	nickname       string
	targetSeasonID string
	reply          chan domain.ProfileCommerceResponse
}
type pMsgSetClock struct {
	fn   func() time.Time
	done chan struct{}
}
type pMsgStop struct{ done chan struct{} }

func (pMsgGet) isProfileMsg()            {}
func (pMsgEquip) isProfileMsg()          {}
func (pMsgUnlock) isProfileMsg()         {}
func (pMsgGrantXP) isProfileMsg()        {}
func (pMsgClaimTier) isProfileMsg()      {}
func (pMsgRewardedAd) isProfileMsg()     {}
func (pMsgGift) isProfileMsg()           {}
func (pMsgBattleProgress) isProfileMsg() {}
func (pMsgSetRecall) isProfileMsg()      {}
func (pMsgSetClock) isProfileMsg()       {}
func (pMsgStop) isProfileMsg()           {}

// ProfileActor 独立单协程串行维护玩家纯外观、永不过期游历、多季自动循环/往季徽章追忆与 3 周滚存蓄水池
type ProfileActor struct {
	inbox     chan profileMsg
	stopped   chan struct{}
	stopOnce  sync.Once
	storePath string
	nowFunc   func() time.Time

	profiles map[string]*domain.PlayerCommerceProfile
}

func NewProfileActor(storePath string) *ProfileActor {
	p := &ProfileActor{
		inbox:     make(chan profileMsg, 128),
		stopped:   make(chan struct{}),
		storePath: strings.TrimSpace(storePath),
		nowFunc:   time.Now,
		profiles:  make(map[string]*domain.PlayerCommerceProfile),
	}
	p.loadFromDisk()
	go p.loop()
	return p
}

func (p *ProfileActor) now() time.Time {
	if p.nowFunc != nil {
		return p.nowFunc()
	}
	return time.Now()
}

func (p *ProfileActor) SetNowFunc(fn func() time.Time) {
	done := make(chan struct{})
	if p.send(pMsgSetClock{fn: fn, done: done}) {
		select {
		case <-done:
		case <-p.stopped:
		}
	}
}

func (p *ProfileActor) send(msg profileMsg) bool {
	select {
	case p.inbox <- msg:
		return true
	case <-p.stopped:
		return false
	}
}

func (p *ProfileActor) Stop() {
	p.stopOnce.Do(func() {
		done := make(chan struct{})
		select {
		case p.inbox <- pMsgStop{done: done}:
			<-done
		case <-p.stopped:
		}
	})
}

func (p *ProfileActor) GetProfile(playerID, nickname string) domain.PlayerCommerceProfile {
	ch := make(chan domain.PlayerCommerceProfile, 1)
	if !p.send(pMsgGet{playerID: playerID, nickname: nickname, reply: ch}) {
		return domain.PlayerCommerceProfile{PlayerID: playerID, Nickname: nickname}
	}
	select {
	case v := <-ch:
		return v
	case <-p.stopped:
		return domain.PlayerCommerceProfile{PlayerID: playerID, Nickname: nickname}
	}
}

func (p *ProfileActor) BuildCommerceResponse(playerID, nickname string) domain.ProfileCommerceResponse {
	prof := p.GetProfile(playerID, nickname)
	return p.buildCommerceResp(&prof)
}

func (p *ProfileActor) buildCommerceResp(prof *domain.PlayerCommerceProfile) domain.ProfileCommerceResponse {
	cp := cloneProfile(prof)
	active := domain.ResolveActiveSeason(p.now())
	return domain.ProfileCommerceResponse{
		Ok:                      true,
		ZeroPayToWinGuaranteed:  true,
		NeverExpiresPass:        true,
		NoForcedInterstitialAds: true,
		Profile:                 &cp,
		Catalog:                 domain.DefaultFairCommerceCatalog(),
		JourneyTiers:            domain.DefaultEvergreenJourneyTiers(),
		ActiveSeason:            &active,
		AllSeasonThemes:         domain.AllSeasonThemes(),
		RolloverAdMaxPool:       domain.RolloverAdMaxPool,
		RolloverAdMaxWeeks:      domain.RolloverAdMaxWeeks,
	}
}

func (p *ProfileActor) Equip(playerID, nickname string, req domain.EquipCosmeticRequest) domain.ProfileCommerceResponse {
	ch := make(chan domain.ProfileCommerceResponse, 1)
	if !p.send(pMsgEquip{playerID: playerID, nickname: nickname, req: req, reply: ch}) {
		return domain.ProfileCommerceResponse{Ok: false, Error: "profile service stopped"}
	}
	select {
	case v := <-ch:
		return v
	case <-p.stopped:
		return domain.ProfileCommerceResponse{Ok: false, Error: "profile service stopped"}
	}
}

func (p *ProfileActor) Unlock(playerID, nickname string, req domain.UnlockCommerceItemRequest) domain.ProfileCommerceResponse {
	ch := make(chan domain.ProfileCommerceResponse, 1)
	if !p.send(pMsgUnlock{playerID: playerID, nickname: nickname, req: req, reply: ch}) {
		return domain.ProfileCommerceResponse{Ok: false, Error: "profile service stopped"}
	}
	select {
	case v := <-ch:
		return v
	case <-p.stopped:
		return domain.ProfileCommerceResponse{Ok: false, Error: "profile service stopped"}
	}
}

func (p *ProfileActor) GrantJourneyXP(playerID, nickname string, xp, coins int) {
	if strings.TrimSpace(playerID) == "" || (xp <= 0 && coins <= 0) {
		return
	}
	done := make(chan struct{})
	if p.send(pMsgGrantXP{playerID: playerID, nickname: nickname, xp: xp, coins: coins, done: done}) {
		select {
		case <-done:
		case <-p.stopped:
		}
	}
}

func (p *ProfileActor) ClaimJourneyTier(playerID, nickname string, req domain.ClaimJourneyTierRequest) domain.ProfileCommerceResponse {
	ch := make(chan domain.ProfileCommerceResponse, 1)
	if !p.send(pMsgClaimTier{playerID: playerID, nickname: nickname, req: req, reply: ch}) {
		return domain.ProfileCommerceResponse{Ok: false, Error: "profile service stopped"}
	}
	select {
	case v := <-ch:
		return v
	case <-p.stopped:
		return domain.ProfileCommerceResponse{Ok: false, Error: "profile service stopped"}
	}
}

func (p *ProfileActor) RecordVoluntaryRewardedAd(playerID, nickname string, req domain.VoluntaryRewardedAdRequest) domain.VoluntaryRewardedAdResponse {
	ch := make(chan domain.VoluntaryRewardedAdResponse, 1)
	if !p.send(pMsgRewardedAd{playerID: playerID, nickname: nickname, req: req, reply: ch}) {
		return domain.VoluntaryRewardedAdResponse{Ok: false, Error: "profile service stopped"}
	}
	select {
	case v := <-ch:
		return v
	case <-p.stopped:
		return domain.VoluntaryRewardedAdResponse{Ok: false, Error: "profile service stopped"}
	}
}

func (p *ProfileActor) GiftCosmetic(senderID, senderName string, req domain.GiftCosmeticRequest) domain.GiftCosmeticResponse {
	ch := make(chan domain.GiftCosmeticResponse, 1)
	if !p.send(pMsgGift{senderID: senderID, senderName: senderName, req: req, reply: ch}) {
		return domain.GiftCosmeticResponse{Ok: false, Error: "profile service stopped"}
	}
	select {
	case v := <-ch:
		return v
	case <-p.stopped:
		return domain.GiftCosmeticResponse{Ok: false, Error: "profile service stopped"}
	}
}

func (p *ProfileActor) RecordBattleProgress(playerID, nickname, mode string, victory bool) {
	if strings.TrimSpace(playerID) == "" || playerID == "system" {
		return
	}
	done := make(chan struct{})
	if p.send(pMsgBattleProgress{playerID: playerID, nickname: nickname, mode: mode, victory: victory, done: done}) {
		select {
		case <-done:
		case <-p.stopped:
		}
	}
}

func (p *ProfileActor) SetRecallTarget(playerID, nickname, targetSeasonID string) domain.ProfileCommerceResponse {
	ch := make(chan domain.ProfileCommerceResponse, 1)
	if !p.send(pMsgSetRecall{playerID: playerID, nickname: nickname, targetSeasonID: targetSeasonID, reply: ch}) {
		return domain.ProfileCommerceResponse{Ok: false, Error: "profile service stopped"}
	}
	select {
	case v := <-ch:
		return v
	case <-p.stopped:
		return domain.ProfileCommerceResponse{Ok: false, Error: "profile service stopped"}
	}
}

func (p *ProfileActor) loop() {
	defer close(p.stopped)
	for raw := range p.inbox {
		switch m := raw.(type) {
		case pMsgGet:
			prof := p.ensureProfile(m.playerID, m.nickname)
			m.reply <- cloneProfile(prof)
		case pMsgEquip:
			m.reply <- p.handleEquip(m)
		case pMsgUnlock:
			m.reply <- p.handleUnlock(m)
		case pMsgGrantXP:
			prof := p.ensureProfile(m.playerID, m.nickname)
			if m.xp > 0 {
				prof.JourneyXP += m.xp
				prof.JourneyLevel = computeJourneyLevel(prof.JourneyXP)
			}
			if m.coins > 0 {
				prof.CosmeticCoins += m.coins
			}
			p.persistToDisk()
			close(m.done)
		case pMsgClaimTier:
			m.reply <- p.handleClaimTier(m)
		case pMsgRewardedAd:
			m.reply <- p.handleRewardedAd(m)
		case pMsgGift:
			m.reply <- p.handleGift(m)
		case pMsgBattleProgress:
			p.handleBattleProgress(m)
			close(m.done)
		case pMsgSetRecall:
			m.reply <- p.handleSetRecall(m)
		case pMsgSetClock:
			if m.fn != nil {
				p.nowFunc = m.fn
			} else {
				p.nowFunc = time.Now
			}
			close(m.done)
		case pMsgStop:
			p.persistToDisk()
			close(m.done)
			return
		}
	}
}

func (p *ProfileActor) ensureProfile(playerID, nickname string) *domain.PlayerCommerceProfile {
	id := strings.TrimSpace(playerID)
	if id == "" {
		id = "guest"
	}
	if prof, ok := p.profiles[id]; ok {
		if strings.TrimSpace(nickname) != "" {
			prof.Nickname = nickname
		}
		p.syncSeasonAndRollover(prof)
		return prof
	}
	if strings.TrimSpace(nickname) == "" {
		nickname = "云间城主"
	}
	prof := &domain.PlayerCommerceProfile{
		PlayerID:             id,
		Nickname:             nickname,
		CosmeticCoins:        120, // 新城主见面礼：福禄纪念币，可免费体验外观直购
		OwnedItems:           []string{"theme_classic", "theme_spring_festival", "tower_skin_default", "frame_default"},
		EquippedTheme:        "theme_spring_festival",
		EquippedTowerSkin:    "tower_skin_default",
		EquippedFrame:        "frame_default",
		ShareThemeInRoom:     true,
		JourneyLevel:         0,
		ClaimedFreeTiers:     []int{},
		ClaimedPassTiers:     []int{},
		UnlockedSeasonBadges: []string{},
	}
	p.syncSeasonAndRollover(prof)
	p.profiles[id] = prof
	return prof
}

// syncSeasonAndRollover 按权威时钟刷新当届轻进度与 3 周滚存蓄水池（永久徽章永不收回，零每日打卡清零）
func (p *ProfileActor) syncSeasonAndRollover(prof *domain.PlayerCommerceProfile) {
	now := p.now()
	active := domain.ResolveActiveSeason(now)
	if prof.SeasonTerm < active.SeasonTerm {
		prof.SeasonTerm = active.SeasonTerm
		prof.SeasonPoints = 0
	}
	if prof.UnlockedSeasonBadges == nil {
		prof.UnlockedSeasonBadges = []string{}
	}
	wStart, rem := domain.ResolveRolloverAdQuota(prof.RolloverAdWeekStartUnix, prof.RolloverAdQuotaRemaining, now)
	prof.RolloverAdWeekStartUnix = wStart
	prof.RolloverAdQuotaRemaining = rem
	prof.TotalCombatBonus = 0
}

func (p *ProfileActor) handleEquip(m pMsgEquip) domain.ProfileCommerceResponse {
	prof := p.ensureProfile(m.playerID, m.nickname)
	if m.req.ShareThemeInRoom != nil {
		prof.ShareThemeInRoom = *m.req.ShareThemeInRoom
	}
	cat := strings.ToLower(strings.TrimSpace(m.req.Category))
	itemID := strings.TrimSpace(m.req.ItemID)
	if cat != "" && cat != "share_toggle" {
		if !hasOwnedOrTrial(prof, itemID, time.Now().Unix()) {
			return domain.ProfileCommerceResponse{Ok: false, Error: "尚未解锁该外观（可用福禄纪念币免费兑换或明码直购）"}
		}
		switch cat {
		case "theme":
			prof.EquippedTheme = itemID
		case "tower_skin":
			prof.EquippedTowerSkin = itemID
		case "avatar_frame":
			prof.EquippedFrame = itemID
		case "title":
			prof.EquippedTitle = itemID
		case "banner":
			prof.EquippedBanner = itemID
		case "mvp_action":
			prof.EquippedMvpAction = itemID
		case "chat_bubble":
			prof.EquippedChatBubble = itemID
		case "emote_pack":
			prof.EquippedEmotePack = itemID
		default:
			return domain.ProfileCommerceResponse{Ok: false, Error: "不支持的外观槽位：" + cat}
		}
	}
	prof.TotalCombatBonus = 0 // 强约束：装备任何外观后战力加成恒为 0
	p.persistToDisk()
	return p.buildCommerceResp(prof)
}

func (p *ProfileActor) handleUnlock(m pMsgUnlock) domain.ProfileCommerceResponse {
	prof := p.ensureProfile(m.playerID, m.nickname)
	item, ok := domain.LookupCatalogItem(strings.TrimSpace(m.req.ItemID))
	if !ok {
		return domain.ProfileCommerceResponse{Ok: false, Error: "未知商品或外观编号"}
	}
	if !item.ZeroPayToWin || item.CombatBonus != 0 {
		return domain.ProfileCommerceResponse{Ok: false, Error: "违反零数值付费红线（combat_bonus != 0），拒绝解锁"}
	}
	src := strings.ToLower(strings.TrimSpace(m.req.Source))
	if src == "" {
		src = "cosmetic_coins"
	}
	if !containsString(prof.OwnedItems, item.ItemID) {
		if src == "cosmetic_coins" {
			if item.CosmeticCoinsCost <= 0 && item.PriceCNY > 0 {
				return domain.ProfileCommerceResponse{Ok: false, Error: "该特权/DLC/组合包需通过对应渠道直购接口解锁"}
			}
			if prof.CosmeticCoins < item.CosmeticCoinsCost {
				return domain.ProfileCommerceResponse{Ok: false, Error: fmt.Sprintf("福禄纪念币不足（需要 %d，当前 %d）", item.CosmeticCoinsCost, prof.CosmeticCoins)}
			}
			prof.CosmeticCoins -= item.CosmeticCoinsCost
		}
		grantItem(prof, item.ItemID)
		for _, subID := range item.BundleItemIDs {
			grantItem(prof, subID)
		}
		// 特权项与合集 DLC 解锁联动
		switch item.ItemID {
		case "entitlement_ad_free_forever":
			prof.AdFreeForever = true
		case "pass_evergreen_journey":
			prof.JourneyPassOwned = true
		}
		prof.TotalCombatBonus = 0
		p.persistToDisk()
	}
	return p.buildCommerceResp(prof)
}

func (p *ProfileActor) handleClaimTier(m pMsgClaimTier) domain.ProfileCommerceResponse {
	prof := p.ensureProfile(m.playerID, m.nickname)
	track := strings.ToLower(strings.TrimSpace(m.req.Track))
	if track != "free" && track != "pass" {
		return domain.ProfileCommerceResponse{Ok: false, Error: "track 仅支持 free 或 pass"}
	}
	var tierDef *domain.JourneyTier
	for _, t := range domain.DefaultEvergreenJourneyTiers() {
		if t.Tier == m.req.Tier {
			tc := t
			tierDef = &tc
			break
		}
	}
	if tierDef == nil {
		return domain.ProfileCommerceResponse{Ok: false, Error: "游历阶梯不存在"}
	}
	if prof.JourneyXP < tierDef.RequiredXP {
		return domain.ProfileCommerceResponse{Ok: false, Error: fmt.Sprintf("游历经验不足（需要 %d，当前 %d）", tierDef.RequiredXP, prof.JourneyXP)}
	}
	if track == "free" {
		if containsInt(prof.ClaimedFreeTiers, tierDef.Tier) {
			return domain.ProfileCommerceResponse{Ok: false, Error: "该阶梯免费奖励已领取"}
		}
		prof.ClaimedFreeTiers = append(prof.ClaimedFreeTiers, tierDef.Tier)
		prof.CosmeticCoins += tierDef.FreeCosmeticCoins
		if _, ok := domain.LookupCatalogItem(tierDef.FreeRewardID); ok {
			grantItem(prof, tierDef.FreeRewardID)
		}
	} else {
		if !prof.JourneyPassOwned {
			return domain.ProfileCommerceResponse{Ok: false, Error: "需先解锁永不过期「云间游历通行证」"}
		}
		if containsInt(prof.ClaimedPassTiers, tierDef.Tier) {
			return domain.ProfileCommerceResponse{Ok: false, Error: "该阶梯高级奖励已领取"}
		}
		prof.ClaimedPassTiers = append(prof.ClaimedPassTiers, tierDef.Tier)
		prof.CosmeticCoins += tierDef.PassCosmeticCoins
		if _, ok := domain.LookupCatalogItem(tierDef.PassRewardID); ok {
			grantItem(prof, tierDef.PassRewardID)
		}
	}
	p.persistToDisk()
	return p.buildCommerceResp(prof)
}

func (p *ProfileActor) handleBattleProgress(m pMsgBattleProgress) {
	prof := p.ensureProfile(m.playerID, m.nickname)
	xp := 35
	coins := 15
	seasonPts := 1
	if m.victory {
		xp = 80
		coins = 35
		seasonPts = 3
	}
	prof.JourneyXP += xp
	prof.JourneyLevel = computeJourneyLevel(prof.JourneyXP)
	prof.CosmeticCoins += coins

	// 1. 瑞兽迎春累计 3 胜目标（零体力、零每日次数上限、随时打完永久领徽章）
	if strings.EqualFold(strings.TrimSpace(m.mode), "festival_beast") && m.victory {
		prof.FestivalBeastWins++
		if prof.FestivalBeastWins >= domain.FestivalBeastTargetWins {
			prof.FestivalBadgeUnlocked = true
			if !containsString(prof.UnlockedSeasonBadges, domain.FestivalBeastBadgeID) {
				prof.UnlockedSeasonBadges = append(prof.UnlockedSeasonBadges, domain.FestivalBeastBadgeID)
			}
		}
	}

	// 2. 多季自动循环轻进度（12 点无每日上限）+ 满级后自动「往季永久徽章追忆」（消除绝版焦虑）
	active := domain.ResolveActiveSeason(p.now())
	overflow := 0
	if prof.SeasonPoints < active.GoalPoints {
		need := active.GoalPoints - prof.SeasonPoints
		if seasonPts >= need {
			prof.SeasonPoints = active.GoalPoints
			overflow = seasonPts - need
		} else {
			prof.SeasonPoints += seasonPts
		}
		if prof.SeasonPoints >= active.GoalPoints && !containsString(prof.UnlockedSeasonBadges, active.Theme.BadgeID) {
			prof.UnlockedSeasonBadges = append(prof.UnlockedSeasonBadges, active.Theme.BadgeID)
		}
	} else {
		overflow = seasonPts
	}

	if overflow > 0 {
		targetTheme, ok := domain.LookupSeasonTheme(prof.RecallTargetSeasonID)
		if !ok || containsString(prof.UnlockedSeasonBadges, targetTheme.BadgeID) {
			prof.RecallTargetSeasonID = ""
			for _, th := range domain.AllSeasonThemes() {
				if !containsString(prof.UnlockedSeasonBadges, th.BadgeID) {
					prof.RecallTargetSeasonID = th.SeasonID
					targetTheme = th
					ok = true
					break
				}
			}
		}
		if ok && prof.RecallTargetSeasonID != "" {
			prof.RecallPoints += overflow
			if prof.RecallPoints >= targetTheme.GoalPoints {
				prof.RecallPoints -= targetTheme.GoalPoints
				if !containsString(prof.UnlockedSeasonBadges, targetTheme.BadgeID) {
					prof.UnlockedSeasonBadges = append(prof.UnlockedSeasonBadges, targetTheme.BadgeID)
				}
				prof.RecallTargetSeasonID = ""
			}
		}
	}
	prof.TotalCombatBonus = 0
	p.persistToDisk()
}

func (p *ProfileActor) handleSetRecall(m pMsgSetRecall) domain.ProfileCommerceResponse {
	prof := p.ensureProfile(m.playerID, m.nickname)
	target, ok := domain.LookupSeasonTheme(m.targetSeasonID)
	if !ok {
		return domain.ProfileCommerceResponse{Ok: false, Error: "未知的往季主题编号"}
	}
	if containsString(prof.UnlockedSeasonBadges, target.BadgeID) {
		return domain.ProfileCommerceResponse{Ok: false, Error: "已永久拥有该季纪念徽章，请选择其他未解锁往季主题"}
	}
	prof.RecallTargetSeasonID = target.SeasonID
	p.persistToDisk()
	return p.buildCommerceResp(prof)
}

func (p *ProfileActor) handleRewardedAd(m pMsgRewardedAd) domain.VoluntaryRewardedAdResponse {
	prof := p.ensureProfile(m.playerID, m.nickname)
	placement := strings.ToLower(strings.TrimSpace(m.req.Placement))
	skipped := prof.AdFreeForever

	if prof.RolloverAdQuotaRemaining <= 0 {
		return domain.VoluntaryRewardedAdResponse{
			Ok:                     false,
			Error:                  "本周滚动蓄水池自愿激励额度已用完（每周一自动补充 +14，最多滚存 3 周 42 次，绝无每日打卡清零）",
			RolloverQuotaRemaining: 0,
			RolloverQuotaMax:       domain.RolloverAdMaxPool,
		}
	}

	switch placement {
	case "blessing_reroll":
		prof.RolloverAdQuotaRemaining--
		p.persistToDisk()
		msg := fmt.Sprintf("已登记纯自愿激励权益：本局守城可免费重随祝福 1 次（蓄水池剩余 %d/%d）。", prof.RolloverAdQuotaRemaining, domain.RolloverAdMaxPool)
		if skipped {
			msg = fmt.Sprintf("永久免广告特权卡生效：免广告直接获得祝福重随（蓄水池剩余 %d/%d）！", prof.RolloverAdQuotaRemaining, domain.RolloverAdMaxPool)
		}
		return domain.VoluntaryRewardedAdResponse{
			Ok:                     true,
			SkippedByAdFreeCard:    skipped,
			RolloverQuotaRemaining: prof.RolloverAdQuotaRemaining,
			RolloverQuotaMax:       domain.RolloverAdMaxPool,
			Message:                msg,
		}
	case "cosmetic_coin_bonus":
		prof.RolloverAdQuotaRemaining--
		prof.CosmeticCoins += 40
		p.persistToDisk()
		msg := fmt.Sprintf("纯自愿激励奖励已发放：福禄纪念币 +40（蓄水池剩余 %d/%d，每周自动滚存最多 3 周）。", prof.RolloverAdQuotaRemaining, domain.RolloverAdMaxPool)
		if skipped {
			msg = fmt.Sprintf("永久免广告特权卡生效：免广告直接领取福禄纪念币 +40（蓄水池剩余 %d/%d）！", prof.RolloverAdQuotaRemaining, domain.RolloverAdMaxPool)
		}
		return domain.VoluntaryRewardedAdResponse{
			Ok:                     true,
			SkippedByAdFreeCard:    skipped,
			GrantedCosmeticCoins:   40,
			RolloverQuotaRemaining: prof.RolloverAdQuotaRemaining,
			RolloverQuotaMax:       domain.RolloverAdMaxPool,
			Message:                msg,
		}
	case "theme_trial_24h":
		target := strings.TrimSpace(m.req.TargetItemID)
		if target == "" {
			target = "tower_skin_five_thunder"
		}
		if _, ok := domain.LookupCatalogItem(target); !ok {
			return domain.VoluntaryRewardedAdResponse{Ok: false, Error: "试穿外观编号无效"}
		}
		prof.RolloverAdQuotaRemaining--
		until := p.now().Add(24 * time.Hour).Unix()
		prof.ThemeTrialItemID = target
		prof.ThemeTrialUntilUnix = until
		p.persistToDisk()
		msg := fmt.Sprintf("已开启外观【%s】24 小时免费试穿（蓄水池剩余 %d/%d）！", target, prof.RolloverAdQuotaRemaining, domain.RolloverAdMaxPool)
		if skipped {
			msg = fmt.Sprintf("永久免广告特权卡生效：免广告直接开启【%s】24 小时试穿（蓄水池剩余 %d/%d）！", target, prof.RolloverAdQuotaRemaining, domain.RolloverAdMaxPool)
		}
		return domain.VoluntaryRewardedAdResponse{
			Ok:                     true,
			SkippedByAdFreeCard:    skipped,
			TrialItemID:            target,
			TrialUntilUnix:         until,
			RolloverQuotaRemaining: prof.RolloverAdQuotaRemaining,
			RolloverQuotaMax:       domain.RolloverAdMaxPool,
			Message:                msg,
		}
	default:
		return domain.VoluntaryRewardedAdResponse{Ok: false, Error: "不支持的激励场景（严禁插屏与数值广告）"}
	}
}

func (p *ProfileActor) handleGift(m pMsgGift) domain.GiftCosmeticResponse {
	targetID := strings.TrimSpace(m.req.TargetPlayerID)
	if targetID == "" || targetID == m.senderID {
		return domain.GiftCosmeticResponse{Ok: false, Error: "请选择一位好友城主赠送纯外观"}
	}
	item, ok := domain.LookupCatalogItem(strings.TrimSpace(m.req.ItemID))
	if !ok {
		return domain.GiftCosmeticResponse{Ok: false, Error: "赠礼外观编号无效"}
	}
	if !item.ZeroPayToWin || item.CombatBonus != 0 {
		return domain.GiftCosmeticResponse{Ok: false, Error: "仅允许赠送零数值纯外观"}
	}
	sender := p.ensureProfile(m.senderID, m.senderName)
	target := p.ensureProfile(targetID, m.req.TargetNickname)
	cost := item.CosmeticCoinsCost
	if cost > 0 {
		if sender.CosmeticCoins < cost {
			return domain.GiftCosmeticResponse{Ok: false, Error: fmt.Sprintf("福禄纪念币不足（赠礼需 %d，当前 %d）", cost, sender.CosmeticCoins)}
		}
		sender.CosmeticCoins -= cost
	}
	grantItem(target, item.ItemID)
	for _, sub := range item.BundleItemIDs {
		grantItem(target, sub)
	}
	msg := strings.TrimSpace(m.req.Message)
	if msg == "" {
		msg = "赠你一份新春道家外观，开黑同游大吉！"
	}
	target.GiftsReceived = append(target.GiftsReceived, domain.CosmeticGiftRecord{
		FromPlayerID: sender.PlayerID,
		FromNickname: sender.Nickname,
		ItemID:       item.ItemID,
		ItemName:     item.Name,
		Message:      msg,
		SentAtUnix:   time.Now().Unix(),
	})
	if len(target.GiftsReceived) > 20 {
		target.GiftsReceived = target.GiftsReceived[len(target.GiftsReceived)-20:]
	}
	sender.JourneyXP += 25
	sender.JourneyLevel = computeJourneyLevel(sender.JourneyXP)
	target.TotalCombatBonus = 0
	p.persistToDisk()
	return domain.GiftCosmeticResponse{
		Ok:             true,
		ItemID:         item.ItemID,
		TargetPlayerID: target.PlayerID,
		CombatBonus:    0,
		Message:        fmt.Sprintf("已向好友【%s】赠送纯外观《%s》（0 数值加成，游历经验 +25）！", target.Nickname, item.Name),
	}
}

func (p *ProfileActor) loadFromDisk() {
	if p.storePath == "" {
		return
	}
	raw, err := os.ReadFile(p.storePath)
	if err != nil {
		return
	}
	var list []*domain.PlayerCommerceProfile
	if err := json.Unmarshal(raw, &list); err != nil {
		log.Printf("profile_actor event=load_failed path=%s err=%v", p.storePath, err)
		return
	}
	for _, prof := range list {
		if prof != nil && prof.PlayerID != "" {
			p.profiles[prof.PlayerID] = prof
		}
	}
}

func (p *ProfileActor) persistToDisk() {
	if p.storePath == "" {
		return
	}
	dir := filepath.Dir(p.storePath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	list := make([]*domain.PlayerCommerceProfile, 0, len(p.profiles))
	for _, prof := range p.profiles {
		list = append(list, prof)
	}
	raw, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return
	}
	tmp := p.storePath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, p.storePath)
}

func computeJourneyLevel(xp int) int {
	lvl := 0
	for _, t := range domain.DefaultEvergreenJourneyTiers() {
		if xp >= t.RequiredXP {
			lvl = t.Tier
		}
	}
	return lvl
}

func hasOwnedOrTrial(prof *domain.PlayerCommerceProfile, itemID string, nowUnix int64) bool {
	if containsString(prof.OwnedItems, itemID) {
		return true
	}
	return prof.ThemeTrialItemID == itemID && prof.ThemeTrialUntilUnix > nowUnix
}

func grantItem(prof *domain.PlayerCommerceProfile, itemID string) {
	if !containsString(prof.OwnedItems, itemID) {
		prof.OwnedItems = append(prof.OwnedItems, itemID)
	}
}

func containsString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func containsInt(list []int, target int) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

func cloneProfile(src *domain.PlayerCommerceProfile) domain.PlayerCommerceProfile {
	cp := *src
	cp.TotalCombatBonus = 0
	cp.OwnedItems = append([]string(nil), src.OwnedItems...)
	cp.ClaimedFreeTiers = append([]int(nil), src.ClaimedFreeTiers...)
	cp.ClaimedPassTiers = append([]int(nil), src.ClaimedPassTiers...)
	cp.GiftsReceived = append([]domain.CosmeticGiftRecord(nil), src.GiftsReceived...)
	cp.UnlockedSeasonBadges = append([]string(nil), src.UnlockedSeasonBadges...)
	return cp
}
