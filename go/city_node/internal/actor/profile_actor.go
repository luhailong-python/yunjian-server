package actor

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"city_node/internal/domain"
	"city_node/internal/store"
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
	platform string
	req      domain.EquipCosmeticRequest
	reply    chan domain.ProfileCommerceResponse
}
type pMsgUnlock struct {
	playerID string
	nickname string
	platform string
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
	platform string
	req      domain.ClaimJourneyTierRequest
	reply    chan domain.ProfileCommerceResponse
}
type pMsgSelectBook struct {
	playerID string
	nickname string
	platform string
	bookID   string
	reply    chan domain.ProfileCommerceResponse
}
type pMsgBuySeries struct {
	playerID string
	nickname string
	platform string
	req      domain.BuySeriesBundleRequest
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
	platform   string
	req        domain.GiftCosmeticRequest
	reply      chan domain.GiftCosmeticResponse
}
type pMsgRevokeGift struct {
	callerID string
	req      domain.RevokeGiftRequest
	reply    chan domain.RevokeGiftResponse
}
type pMsgConsumeCelebration struct {
	playerID string
	nickname string
	itemID   string
	reply    chan celebrationConsumeRes
}
type celebrationConsumeRes struct {
	ok  bool
	err string
}
type pMsgCreditCelebration struct {
	playerID string
	nickname string
	coins    int
	reply    chan celebrationCreditRes
}
type celebrationCreditRes struct {
	granted int
	used    int
	cap     int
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
	platform       string
	targetSeasonID string
	reply          chan domain.ProfileCommerceResponse
}
type pMsgSetClock struct {
	fn   func() time.Time
	done chan struct{}
}
type pMsgStop struct{ done chan struct{} }

func (pMsgGet) isProfileMsg()                {}
func (pMsgEquip) isProfileMsg()              {}
func (pMsgUnlock) isProfileMsg()             {}
func (pMsgGrantXP) isProfileMsg()            {}
func (pMsgClaimTier) isProfileMsg()          {}
func (pMsgSelectBook) isProfileMsg()         {}
func (pMsgBuySeries) isProfileMsg()          {}
func (pMsgRewardedAd) isProfileMsg()         {}
func (pMsgGift) isProfileMsg()               {}
func (pMsgRevokeGift) isProfileMsg()         {}
func (pMsgConsumeCelebration) isProfileMsg() {}
func (pMsgCreditCelebration) isProfileMsg()  {}
func (pMsgBattleProgress) isProfileMsg()     {}
func (pMsgSetRecall) isProfileMsg()          {}
func (pMsgSetClock) isProfileMsg()           {}
func (pMsgStop) isProfileMsg()               {}

// ProfileActor 独立单协程串行维护玩家纯外观、5期永不绝版书架、按缺口8.5折补齐包、全城同乐周封顶、赠礼退款收回闸与3周滚存蓄水池
type ProfileActor struct {
	inbox     chan profileMsg
	stopped   chan struct{}
	stopOnce  sync.Once
	storePath string
	nowFunc   func() time.Time
	giftSeq   int64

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
	return p.BuildCommerceResponseForPlatform(playerID, nickname, "")
}

func (p *ProfileActor) BuildCommerceResponseForPlatform(playerID, nickname, platform string) domain.ProfileCommerceResponse {
	prof := p.GetProfile(playerID, nickname)
	return p.buildCommerceResp(&prof, platform)
}

func (p *ProfileActor) buildCommerceResp(prof *domain.PlayerCommerceProfile, platform string) domain.ProfileCommerceResponse {
	cp := cloneProfile(prof)
	active := domain.ResolveActiveSeason(p.now())
	policy := domain.ResolveCommercePolicy(platform)
	return domain.ProfileCommerceResponse{
		Ok:                      true,
		ZeroPayToWinGuaranteed:  true,
		NeverExpiresPass:        true,
		NoForcedInterstitialAds: true,
		Profile:                 &cp,
		Catalog:                 domain.DefaultFairCommerceCatalog(),
		JourneyTiers:            domain.DefaultEvergreenJourneyTiers(),
		JourneyBooks:            domain.DefaultJourneyBooks(),
		SeriesBundles:           domain.BuildAllSeriesOffers(cp.OwnedItems),
		CommercePolicy:          policy,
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
	return p.UnlockForPlatform(playerID, nickname, "", req)
}

func (p *ProfileActor) UnlockForPlatform(playerID, nickname, platform string, req domain.UnlockCommerceItemRequest) domain.ProfileCommerceResponse {
	ch := make(chan domain.ProfileCommerceResponse, 1)
	if !p.send(pMsgUnlock{playerID: playerID, nickname: nickname, platform: platform, req: req, reply: ch}) {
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

func (p *ProfileActor) SelectJourneyBook(playerID, nickname, bookID string) domain.ProfileCommerceResponse {
	ch := make(chan domain.ProfileCommerceResponse, 1)
	if !p.send(pMsgSelectBook{playerID: playerID, nickname: nickname, bookID: bookID, reply: ch}) {
		return domain.ProfileCommerceResponse{Ok: false, Error: "profile service stopped"}
	}
	select {
	case v := <-ch:
		return v
	case <-p.stopped:
		return domain.ProfileCommerceResponse{Ok: false, Error: "profile service stopped"}
	}
}

func (p *ProfileActor) BuySeriesBundle(playerID, nickname, platform string, req domain.BuySeriesBundleRequest) domain.ProfileCommerceResponse {
	ch := make(chan domain.ProfileCommerceResponse, 1)
	if !p.send(pMsgBuySeries{playerID: playerID, nickname: nickname, platform: platform, req: req, reply: ch}) {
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
	return p.GiftCosmeticForPlatform(senderID, senderName, "", req)
}

func (p *ProfileActor) GiftCosmeticForPlatform(senderID, senderName, platform string, req domain.GiftCosmeticRequest) domain.GiftCosmeticResponse {
	ch := make(chan domain.GiftCosmeticResponse, 1)
	if !p.send(pMsgGift{senderID: senderID, senderName: senderName, platform: platform, req: req, reply: ch}) {
		return domain.GiftCosmeticResponse{Ok: false, Error: "profile service stopped"}
	}
	select {
	case v := <-ch:
		return v
	case <-p.stopped:
		return domain.GiftCosmeticResponse{Ok: false, Error: "profile service stopped"}
	}
}

func (p *ProfileActor) RevokeGift(callerID string, req domain.RevokeGiftRequest) domain.RevokeGiftResponse {
	ch := make(chan domain.RevokeGiftResponse, 1)
	if !p.send(pMsgRevokeGift{callerID: callerID, req: req, reply: ch}) {
		return domain.RevokeGiftResponse{Ok: false, Error: "profile service stopped"}
	}
	select {
	case v := <-ch:
		return v
	case <-p.stopped:
		return domain.RevokeGiftResponse{Ok: false, Error: "profile service stopped"}
	}
}

func (p *ProfileActor) ConsumeCelebrationItem(playerID, nickname, itemID string) (bool, string) {
	ch := make(chan celebrationConsumeRes, 1)
	if !p.send(pMsgConsumeCelebration{playerID: playerID, nickname: nickname, itemID: itemID, reply: ch}) {
		return false, "profile service stopped"
	}
	select {
	case v := <-ch:
		return v.ok, v.err
	case <-p.stopped:
		return false, "profile service stopped"
	}
}

func (p *ProfileActor) CreditCelebrationClaim(playerID, nickname string, coins int) (granted, used, cap int) {
	ch := make(chan celebrationCreditRes, 1)
	if !p.send(pMsgCreditCelebration{playerID: playerID, nickname: nickname, coins: coins, reply: ch}) {
		return 0, 0, domain.CelebrationWeeklyCoinCap
	}
	select {
	case v := <-ch:
		return v.granted, v.used, v.cap
	case <-p.stopped:
		return 0, 0, domain.CelebrationWeeklyCoinCap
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
				addJourneyXP(prof, m.xp)
			}
			if m.coins > 0 {
				prof.CosmeticCoins += m.coins
			}
			p.persistToDisk()
			close(m.done)
		case pMsgClaimTier:
			m.reply <- p.handleClaimTier(m)
		case pMsgSelectBook:
			m.reply <- p.handleSelectBook(m)
		case pMsgBuySeries:
			m.reply <- p.handleBuySeries(m)
		case pMsgRewardedAd:
			m.reply <- p.handleRewardedAd(m)
		case pMsgGift:
			m.reply <- p.handleGift(m)
		case pMsgRevokeGift:
			m.reply <- p.handleRevokeGift(m)
		case pMsgConsumeCelebration:
			m.reply <- p.handleConsumeCelebration(m)
		case pMsgCreditCelebration:
			m.reply <- p.handleCreditCelebration(m)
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
		ensureJourneyBooks(prof)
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
		ActiveJourneyBookID:  "book_spring_fortune",
		JourneyLevel:         0,
		ClaimedFreeTiers:     []int{},
		ClaimedPassTiers:     []int{},
		UnlockedSeasonBadges: []string{},
		CelebrationInventory: []domain.CelebrationStock{{ItemID: "celebrate_lantern", Count: 1}}, // 见面送 1 盏免费孔明灵灯体验全城同乐
	}
	p.syncSeasonAndRollover(prof)
	ensureJourneyBooks(prof)
	p.profiles[id] = prof
	return prof
}

// ensureJourneyBooks 保证 5 本永不绝版游历书目全部存在，并与旧版卷一顶层字段双向兼容同步
func ensureJourneyBooks(prof *domain.PlayerCommerceProfile) {
	defs := domain.DefaultJourneyBooks()
	existing := make(map[string]*domain.JourneyBookProgress, len(prof.JourneyBooks))
	for i := range prof.JourneyBooks {
		b := &prof.JourneyBooks[i]
		existing[b.BookID] = b
	}
	ordered := make([]domain.JourneyBookProgress, 0, len(defs))
	for _, d := range defs {
		if cur, ok := existing[d.BookID]; ok {
			if cur.ClaimedFreeTiers == nil {
				cur.ClaimedFreeTiers = []int{}
			}
			if cur.ClaimedPassTiers == nil {
				cur.ClaimedPassTiers = []int{}
			}
			ordered = append(ordered, *cur)
		} else {
			prog := domain.JourneyBookProgress{
				BookID:           d.BookID,
				ClaimedFreeTiers: []int{},
				ClaimedPassTiers: []int{},
			}
			if d.BookID == "book_spring_fortune" {
				prog.XP = prof.JourneyXP
				prog.Level = computeJourneyLevelForBook(d, prog.XP)
				prog.PassOwned = prof.JourneyPassOwned || containsString(prof.OwnedItems, d.PassItemID)
				prog.ClaimedFreeTiers = append([]int(nil), prof.ClaimedFreeTiers...)
				prog.ClaimedPassTiers = append([]int(nil), prof.ClaimedPassTiers...)
			} else {
				prog.PassOwned = containsString(prof.OwnedItems, d.PassItemID)
			}
			ordered = append(ordered, prog)
		}
	}
	prof.JourneyBooks = ordered
	if strings.TrimSpace(prof.ActiveJourneyBookID) == "" {
		prof.ActiveJourneyBookID = "book_spring_fortune"
	} else if _, ok := domain.LookupJourneyBook(prof.ActiveJourneyBookID); !ok {
		prof.ActiveJourneyBookID = "book_spring_fortune"
	}
	syncLegacyJourneyMirror(prof)
}

func syncLegacyJourneyMirror(prof *domain.PlayerCommerceProfile) {
	if len(prof.JourneyBooks) == 0 {
		return
	}
	// 顶层旧字段同步当前在研书目（默认卷一），确保旧版客户端与既有测试无缝读取
	activeIdx := 0
	for i := range prof.JourneyBooks {
		if prof.JourneyBooks[i].BookID == prof.ActiveJourneyBookID {
			activeIdx = i
			break
		}
	}
	b := prof.JourneyBooks[activeIdx]
	prof.JourneyXP = b.XP
	prof.JourneyLevel = b.Level
	prof.JourneyPassOwned = b.PassOwned
	prof.ClaimedFreeTiers = append([]int(nil), b.ClaimedFreeTiers...)
	prof.ClaimedPassTiers = append([]int(nil), b.ClaimedPassTiers...)
}

// addJourneyXP 严守防刷线：同一时刻只往唯一的 ActiveJourneyBookID 注入经验，满 650 XP 后仅将溢出顺延至下一本未满书目
func addJourneyXP(prof *domain.PlayerCommerceProfile, xp int) {
	if xp <= 0 {
		return
	}
	ensureJourneyBooks(prof)
	defs := domain.DefaultJourneyBooks()
	defByID := make(map[string]domain.JourneyBookDef, len(defs))
	for _, d := range defs {
		defByID[d.BookID] = d
	}

	rem := xp
	startIdx := 0
	for i := range prof.JourneyBooks {
		if prof.JourneyBooks[i].BookID == prof.ActiveJourneyBookID {
			startIdx = i
			break
		}
	}
	for step := 0; step < len(prof.JourneyBooks) && rem > 0; step++ {
		idx := (startIdx + step) % len(prof.JourneyBooks)
		bp := &prof.JourneyBooks[idx]
		def := defByID[bp.BookID]
		maxXP := def.MaxXP
		if maxXP <= 0 {
			maxXP = 650
		}
		if bp.XP >= maxXP {
			continue
		}
		need := maxXP - bp.XP
		if rem >= need {
			bp.XP = maxXP
			bp.Level = computeJourneyLevelForBook(def, bp.XP)
			rem -= need
			// 自动顺延在研目标至下一本未满书目
			for nextStep := 1; nextStep < len(prof.JourneyBooks); nextStep++ {
				nIdx := (idx + nextStep) % len(prof.JourneyBooks)
				nDef := defByID[prof.JourneyBooks[nIdx].BookID]
				if prof.JourneyBooks[nIdx].XP < nDef.MaxXP {
					prof.ActiveJourneyBookID = prof.JourneyBooks[nIdx].BookID
					break
				}
			}
		} else {
			bp.XP += rem
			bp.Level = computeJourneyLevelForBook(def, bp.XP)
			prof.ActiveJourneyBookID = bp.BookID
			rem = 0
		}
	}
	syncLegacyJourneyMirror(prof)
}

// syncSeasonAndRollover 按权威时钟刷新当届轻进度、3 周滚存蓄水池与全城同乐周封顶（抗时钟回拨、零每日打卡）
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

	cStart, cUsed := domain.ResolveCelebrationWeekStart(prof.CelebrationWeekStartUnix, prof.CelebrationWeeklyCoins, now)
	prof.CelebrationWeekStartUnix = cStart
	prof.CelebrationWeeklyCoins = cUsed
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
		if !hasOwnedOrTrial(prof, itemID, p.now().Unix()) {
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
		case "landmark_skin":
			prof.EquippedLandmarkSkin = itemID
		case "vehicle_skin":
			prof.EquippedVehicleSkin = itemID
		case "weather_skin":
			prof.EquippedWeatherSkin = itemID
		case "formation_vfx":
			prof.EquippedFormationVfx = itemID
		case "cursor_skin":
			prof.EquippedCursorSkin = itemID
		default:
			return domain.ProfileCommerceResponse{Ok: false, Error: "不支持的外观槽位：" + cat}
		}
	}
	prof.TotalCombatBonus = 0
	p.persistToDisk()
	return p.buildCommerceResp(prof, m.platform)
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
	if src != "cosmetic_coins" && src != "store_direct" && src != "dlc_entitlement" {
		return domain.ProfileCommerceResponse{Ok: false, Error: "不支持的解锁来源"}
	}
	if src == "dlc_entitlement" && item.Category != "dlc_pack" {
		return domain.ProfileCommerceResponse{Ok: false, Error: "非 DLC 扩展包不支持使用 dlc_entitlement 解锁"}
	}
	policy := domain.ResolveCommercePolicy(m.platform)
	if src != "cosmetic_coins" && !policy.DirectStoreEnabled {
		return domain.ProfileCommerceResponse{Ok: false, Error: "当前渠道为无版号纯 IAA 合规模式，已关闭真钱直购入口"}
	}
	if item.Category == "dlc_pack" && src == "dlc_entitlement" && !policy.DlcEnabled {
		return domain.ProfileCommerceResponse{Ok: false, Error: "当前渠道不支持 PC/主机 DLC 扩展包"}
	}

	// 可复购品类：全城同乐气氛耗材 & 整理槽位扩容
	if item.Category == "celebration" {
		if src == "cosmetic_coins" {
			if prof.CosmeticCoins < item.CosmeticCoinsCost {
				return domain.ProfileCommerceResponse{Ok: false, Error: fmt.Sprintf("福禄纪念币不足（需要 %d，当前 %d）", item.CosmeticCoinsCost, prof.CosmeticCoins)}
			}
			prof.CosmeticCoins -= item.CosmeticCoinsCost
		}
		addCelebrationStock(prof, item.ItemID, 1)
		prof.TotalCombatBonus = 0
		p.persistToDisk()
		return p.buildCommerceResp(prof, m.platform)
	}
	if item.Category == "slot_expand" {
		if item.ItemID == "slot_city_deed" && prof.ExtraCitySlots >= domain.MaxExtraCitySlots {
			return domain.ProfileCommerceResponse{Ok: false, Error: "城池地契已达上限（最多拥有 6 座城池）"}
		}
		if item.ItemID == "slot_blueprint_preset" && prof.ExtraBlueprintSlots >= domain.MaxExtraBlueprintSlots {
			return domain.ProfileCommerceResponse{Ok: false, Error: "城防蓝图预设位已达上限（最多 6 套）"}
		}
		if src == "cosmetic_coins" {
			if prof.CosmeticCoins < item.CosmeticCoinsCost {
				return domain.ProfileCommerceResponse{Ok: false, Error: fmt.Sprintf("福禄纪念币不足（需要 %d，当前 %d）", item.CosmeticCoinsCost, prof.CosmeticCoins)}
			}
			prof.CosmeticCoins -= item.CosmeticCoinsCost
		}
		if item.ItemID == "slot_city_deed" {
			prof.ExtraCitySlots++
		} else if item.ItemID == "slot_blueprint_preset" {
			prof.ExtraBlueprintSlots = minInt(domain.MaxExtraBlueprintSlots, prof.ExtraBlueprintSlots+2)
		}
		prof.TotalCombatBonus = 0
		p.persistToDisk()
		return p.buildCommerceResp(prof, m.platform)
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
		applyGrantedCatalogItem(prof, item)
		prof.TotalCombatBonus = 0
		p.persistToDisk()
	}
	return p.buildCommerceResp(prof, m.platform)
}

func applyGrantedCatalogItem(prof *domain.PlayerCommerceProfile, item domain.CosmeticCatalogItem) {
	grantItem(prof, item.ItemID)
	for _, subID := range item.BundleItemIDs {
		grantItem(prof, subID)
	}
	switch item.ItemID {
	case "entitlement_ad_free_forever":
		prof.AdFreeForever = true
	case "dlc_founder_mayor":
		prof.ExtraCitySlots = minInt(domain.MaxExtraCitySlots, prof.ExtraCitySlots+2)
	}
	if bookDef, ok := domain.LookupJourneyBook(item.ItemID); ok {
		ensureJourneyBooks(prof)
		for i := range prof.JourneyBooks {
			if prof.JourneyBooks[i].BookID == bookDef.BookID {
				prof.JourneyBooks[i].PassOwned = true
			}
		}
		if bookDef.BookID == "book_spring_fortune" {
			prof.JourneyPassOwned = true
		}
		syncLegacyJourneyMirror(prof)
	}
}

func (p *ProfileActor) handleSelectBook(m pMsgSelectBook) domain.ProfileCommerceResponse {
	prof := p.ensureProfile(m.playerID, m.nickname)
	bookDef, ok := domain.LookupJourneyBook(m.bookID)
	if !ok {
		return domain.ProfileCommerceResponse{Ok: false, Error: "未知的游历手记期次"}
	}
	prof.ActiveJourneyBookID = bookDef.BookID
	ensureJourneyBooks(prof)
	p.persistToDisk()
	return p.buildCommerceResp(prof, m.platform)
}

func (p *ProfileActor) handleBuySeries(m pMsgBuySeries) domain.ProfileCommerceResponse {
	prof := p.ensureProfile(m.playerID, m.nickname)
	policy := domain.ResolveCommercePolicy(m.platform)
	src := strings.ToLower(strings.TrimSpace(m.req.Source))
	if src == "" {
		src = "cosmetic_coins"
	}
	if src != "cosmetic_coins" && src != "store_direct" {
		return domain.ProfileCommerceResponse{Ok: false, Error: "不支持的补齐解锁来源"}
	}
	if !policy.DirectStoreEnabled && src != "cosmetic_coins" {
		return domain.ProfileCommerceResponse{Ok: false, Error: "当前渠道为无版号纯 IAA 合规模式，已关闭真钱直购补齐包"}
	}
	var seriesDef *domain.CosmeticSeriesDef
	for _, d := range domain.DefaultCosmeticSeries() {
		if d.SeriesID == strings.TrimSpace(m.req.SeriesID) {
			dc := d
			seriesDef = &dc
			break
		}
	}
	if seriesDef == nil {
		return domain.ProfileCommerceResponse{Ok: false, Error: "未知的外观系列编号"}
	}
	offer := domain.ComputeSeriesOffer(*seriesDef, prof.OwnedItems)
	if offer.Completed || len(offer.MissingItemIDs) == 0 {
		return domain.ProfileCommerceResponse{Ok: false, Error: "该系列外观已全部集齐，无需重复购买"}
	}
	// 严格报价防呆（对标 xuanming B1-4 M-3）：缺失列表或价格不符立刻拒回刷新，绝不多扣 1 分钱
	expMissing := make([]string, 0, len(m.req.ExpectedMissingIDs))
	seen := make(map[string]bool)
	for _, id := range m.req.ExpectedMissingIDs {
		id = strings.TrimSpace(id)
		if id != "" && !seen[id] {
			seen[id] = true
			expMissing = append(expMissing, id)
		}
	}
	sort.Strings(expMissing)
	if len(expMissing) != len(offer.MissingItemIDs) || m.req.ExpectedPriceCNY != offer.DiscountPriceCNY {
		return domain.ProfileCommerceResponse{Ok: false, Error: fmt.Sprintf("系列补齐报价已变动（当前缺 %d 件，8.5 折 ¥%d），已为你刷新目录", len(offer.MissingItemIDs), offer.DiscountPriceCNY)}
	}
	for i := range expMissing {
		if expMissing[i] != offer.MissingItemIDs[i] {
			return domain.ProfileCommerceResponse{Ok: false, Error: "系列缺口清单已变动，请刷新后重试"}
		}
	}
	if strings.EqualFold(strings.TrimSpace(m.req.Source), "cosmetic_coins") {
		coinCost := offer.DiscountPriceCNY * 18
		if prof.CosmeticCoins < coinCost {
			return domain.ProfileCommerceResponse{Ok: false, Error: fmt.Sprintf("福禄纪念币不足（补齐需 %d，当前 %d）", coinCost, prof.CosmeticCoins)}
		}
		prof.CosmeticCoins -= coinCost
	}
	for _, id := range offer.MissingItemIDs {
		grantItem(prof, id)
	}
	prof.TotalCombatBonus = 0
	p.persistToDisk()
	return p.buildCommerceResp(prof, m.platform)
}

func (p *ProfileActor) handleClaimTier(m pMsgClaimTier) domain.ProfileCommerceResponse {
	prof := p.ensureProfile(m.playerID, m.nickname)
	track := strings.ToLower(strings.TrimSpace(m.req.Track))
	if track != "free" && track != "pass" {
		return domain.ProfileCommerceResponse{Ok: false, Error: "track 仅支持 free 或 pass"}
	}
	bookID := strings.TrimSpace(m.req.BookID)
	if bookID == "" {
		bookID = prof.ActiveJourneyBookID
	}
	bookDef, ok := domain.LookupJourneyBook(bookID)
	if !ok {
		return domain.ProfileCommerceResponse{Ok: false, Error: "游历手记期次不存在"}
	}
	var bp *domain.JourneyBookProgress
	for i := range prof.JourneyBooks {
		if prof.JourneyBooks[i].BookID == bookDef.BookID {
			bp = &prof.JourneyBooks[i]
			break
		}
	}
	if bp == nil {
		return domain.ProfileCommerceResponse{Ok: false, Error: "游历手记进度初始化异常"}
	}
	var tierDef *domain.JourneyTier
	for _, t := range bookDef.Tiers {
		if t.Tier == m.req.Tier {
			tc := t
			tierDef = &tc
			break
		}
	}
	if tierDef == nil {
		return domain.ProfileCommerceResponse{Ok: false, Error: "游历阶梯不存在"}
	}
	if bp.XP < tierDef.RequiredXP {
		return domain.ProfileCommerceResponse{Ok: false, Error: fmt.Sprintf("《%s》经验不足（需要 %d，当前 %d）", bookDef.Title, tierDef.RequiredXP, bp.XP)}
	}
	if track == "free" {
		if containsInt(bp.ClaimedFreeTiers, tierDef.Tier) {
			return domain.ProfileCommerceResponse{Ok: false, Error: "该阶梯免费奖励已领取"}
		}
		bp.ClaimedFreeTiers = append(bp.ClaimedFreeTiers, tierDef.Tier)
		prof.CosmeticCoins += tierDef.FreeCosmeticCoins
		if it, found := domain.LookupCatalogItem(tierDef.FreeRewardID); found {
			if it.Category == "celebration" {
				addCelebrationStock(prof, it.ItemID, 1)
			} else {
				grantItem(prof, it.ItemID)
			}
		}
	} else {
		if !bp.PassOwned {
			return domain.ProfileCommerceResponse{Ok: false, Error: fmt.Sprintf("需先解锁永不过期《%s》（¥%d）", bookDef.Title, bookDef.PriceCNY)}
		}
		if containsInt(bp.ClaimedPassTiers, tierDef.Tier) {
			return domain.ProfileCommerceResponse{Ok: false, Error: "该阶梯高级奖励已领取"}
		}
		bp.ClaimedPassTiers = append(bp.ClaimedPassTiers, tierDef.Tier)
		prof.CosmeticCoins += tierDef.PassCosmeticCoins
		if it, found := domain.LookupCatalogItem(tierDef.PassRewardID); found {
			if it.Category == "celebration" {
				addCelebrationStock(prof, it.ItemID, 1)
			} else {
				grantItem(prof, it.ItemID)
			}
		}
	}
	syncLegacyJourneyMirror(prof)
	p.persistToDisk()
	return p.buildCommerceResp(prof, m.platform)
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
	addJourneyXP(prof, xp)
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

	// 2. 多季自动循环轻进度（12 点无每日上限）+ 满级后自动「往季永久徽章追忆」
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
	return p.buildCommerceResp(prof, m.platform)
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
		return domain.VoluntaryRewardedAdResponse{Ok: true, SkippedByAdFreeCard: skipped, RolloverQuotaRemaining: prof.RolloverAdQuotaRemaining, RolloverQuotaMax: domain.RolloverAdMaxPool, Message: msg}
	case "cosmetic_coin_bonus":
		prof.RolloverAdQuotaRemaining--
		prof.CosmeticCoins += 40
		p.persistToDisk()
		msg := fmt.Sprintf("纯自愿激励奖励已发放：福禄纪念币 +40（蓄水池剩余 %d/%d，每周自动滚存最多 3 周）。", prof.RolloverAdQuotaRemaining, domain.RolloverAdMaxPool)
		if skipped {
			msg = fmt.Sprintf("永久免广告特权卡生效：免广告直接领取福禄纪念币 +40（蓄水池剩余 %d/%d）！", prof.RolloverAdQuotaRemaining, domain.RolloverAdMaxPool)
		}
		return domain.VoluntaryRewardedAdResponse{Ok: true, SkippedByAdFreeCard: skipped, GrantedCosmeticCoins: 40, RolloverQuotaRemaining: prof.RolloverAdQuotaRemaining, RolloverQuotaMax: domain.RolloverAdMaxPool, Message: msg}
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
		return domain.VoluntaryRewardedAdResponse{Ok: true, SkippedByAdFreeCard: skipped, TrialItemID: target, TrialUntilUnix: until, RolloverQuotaRemaining: prof.RolloverAdQuotaRemaining, RolloverQuotaMax: domain.RolloverAdMaxPool, Message: msg}
	case "city_quick_repair":
		// 城建灾后一键快修（不碰 PvP 与战力上限，按需触发）
		prof.RolloverAdQuotaRemaining--
		p.persistToDisk()
		msg := fmt.Sprintf("已激活城建灾后一键快修权益（蓄水池剩余 %d/%d，绝不影响战力公平）！", prof.RolloverAdQuotaRemaining, domain.RolloverAdMaxPool)
		if skipped {
			msg = fmt.Sprintf("永久免广告特权卡生效：免广告直接完成全城灾后快修（蓄水池剩余 %d/%d）！", prof.RolloverAdQuotaRemaining, domain.RolloverAdMaxPool)
		}
		return domain.VoluntaryRewardedAdResponse{Ok: true, SkippedByAdFreeCard: skipped, RolloverQuotaRemaining: prof.RolloverAdQuotaRemaining, RolloverQuotaMax: domain.RolloverAdMaxPool, Message: msg}
	case "endless_clutch_shield":
		// 单人娱乐无尽每局限 1 次续命玄玉护盾（严禁用于 PvP 与排行榜）
		prof.RolloverAdQuotaRemaining--
		p.persistToDisk()
		msg := fmt.Sprintf("已登记单人娱乐无尽续命玄玉盾（每局限 1 次、不计榜，蓄水池剩余 %d/%d）！", prof.RolloverAdQuotaRemaining, domain.RolloverAdMaxPool)
		if skipped {
			msg = fmt.Sprintf("永久免广告特权卡生效：免广告直接激活单人无尽玄玉续命盾（蓄水池剩余 %d/%d）！", prof.RolloverAdQuotaRemaining, domain.RolloverAdMaxPool)
		}
		return domain.VoluntaryRewardedAdResponse{Ok: true, SkippedByAdFreeCard: skipped, RolloverQuotaRemaining: prof.RolloverAdQuotaRemaining, RolloverQuotaMax: domain.RolloverAdMaxPool, Message: msg}
	default:
		return domain.VoluntaryRewardedAdResponse{Ok: false, Error: "不支持的激励场景（严禁插屏与数值广告）"}
	}
}

func (p *ProfileActor) handleGift(m pMsgGift) domain.GiftCosmeticResponse {
	policy := domain.ResolveCommercePolicy(m.platform)
	if !policy.GiftEnabled {
		return domain.GiftCosmeticResponse{Ok: false, Error: "当前渠道为无版号纯 IAA 合规模式，已关闭好友赠礼入口"}
	}
	targetID := strings.TrimSpace(m.req.TargetPlayerID)
	if targetID == "" || targetID == m.senderID {
		return domain.GiftCosmeticResponse{Ok: false, Error: "请选择一位好友城主赠送纯外观或游历手记"}
	}
	item, ok := domain.LookupCatalogItem(strings.TrimSpace(m.req.ItemID))
	if !ok {
		return domain.GiftCosmeticResponse{Ok: false, Error: "赠礼外观编号无效"}
	}
	if !item.ZeroPayToWin || item.CombatBonus != 0 {
		return domain.GiftCosmeticResponse{Ok: false, Error: "仅允许赠送零数值纯外观/游历本/免广告卡"}
	}
	if item.Category == "slot_expand" || item.Category == "celebration" {
		return domain.GiftCosmeticResponse{Ok: false, Error: "仅允许赠送永久绑定外观、游历手记或永久免广告卡"}
	}
	sender := p.ensureProfile(m.senderID, m.senderName)
	target := p.ensureProfile(targetID, m.req.TargetNickname)

	// 防重复送闸门（对标 xuanming B2-3）：受赠方已拥有该外观/手记/免广告卡直接拒绝，绝不白扣币
	if containsString(target.OwnedItems, item.ItemID) || (item.ItemID == "entitlement_ad_free_forever" && target.AdFreeForever) {
		return domain.GiftCosmeticResponse{Ok: false, Error: fmt.Sprintf("好友【%s】已拥有《%s》，无需重复赠送", target.Nickname, item.Name)}
	}
	cost := item.CosmeticCoinsCost
	if cost > 0 {
		if sender.CosmeticCoins < cost {
			return domain.GiftCosmeticResponse{Ok: false, Error: fmt.Sprintf("福禄纪念币不足（赠礼需 %d，当前 %d）", cost, sender.CosmeticCoins)}
		}
		sender.CosmeticCoins -= cost
	}
	applyGrantedCatalogItem(target, item)
	msg := strings.TrimSpace(m.req.Message)
	if msg == "" {
		msg = "赠你一份道家招财纯外观，开黑同游大吉！"
	}
	p.giftSeq++
	giftID := fmt.Sprintf("gift_%d_%d", p.now().Unix(), p.giftSeq)
	target.GiftsReceived = append(target.GiftsReceived, domain.CosmeticGiftRecord{
		GiftID:       giftID,
		FromPlayerID: sender.PlayerID,
		FromNickname: sender.Nickname,
		ItemID:       item.ItemID,
		ItemName:     item.Name,
		Message:      msg,
		SentAtUnix:   p.now().Unix(),
	})
	if len(target.GiftsReceived) > 20 {
		target.GiftsReceived = target.GiftsReceived[len(target.GiftsReceived)-20:]
	}
	addJourneyXP(sender, 25)
	target.TotalCombatBonus = 0
	p.persistToDisk()
	return domain.GiftCosmeticResponse{
		Ok:             true,
		GiftID:         giftID,
		ItemID:         item.ItemID,
		TargetPlayerID: target.PlayerID,
		CombatBonus:    0,
		Message:        fmt.Sprintf("已向好友【%s】赠送《%s》（0 数值加成，游历经验 +25）！", target.Nickname, item.Name),
	}
}

// handleRevokeGift 黑卡/渠道拒付精准回收（对标 xuanming M-4）：按 giftId 精准撤销受赠外观与特权，零三角经济坏账
func (p *ProfileActor) handleRevokeGift(m pMsgRevokeGift) domain.RevokeGiftResponse {
	targetID := strings.TrimSpace(m.req.TargetPlayerID)
	giftID := strings.TrimSpace(m.req.GiftID)
	if targetID == "" || giftID == "" {
		return domain.RevokeGiftResponse{Ok: false, Error: "targetPlayerId 与 giftId 必填"}
	}
	target, ok := p.profiles[targetID]
	if !ok {
		return domain.RevokeGiftResponse{Ok: false, Error: "受赠方档案不存在"}
	}
	var rec *domain.CosmeticGiftRecord
	for i := range target.GiftsReceived {
		if target.GiftsReceived[i].GiftID == giftID {
			rec = &target.GiftsReceived[i]
			break
		}
	}
	if rec == nil {
		return domain.RevokeGiftResponse{Ok: false, Error: "未找到该笔赠礼记录"}
	}
	if m.callerID == "" || rec.FromPlayerID != m.callerID {
		return domain.RevokeGiftResponse{Ok: false, Error: "仅原赠礼方或授权管理员可撤销该笔赠礼"}
	}
	if rec.Revoked {
		return domain.RevokeGiftResponse{Ok: false, Error: "该笔赠礼已回收"}
	}
	rec.Revoked = true
	itemID := rec.ItemID
	removeString(&target.OwnedItems, itemID)
	if item, ok := domain.LookupCatalogItem(itemID); ok {
		for _, sub := range item.BundleItemIDs {
			removeString(&target.OwnedItems, sub)
		}
	}
	if itemID == "entitlement_ad_free_forever" {
		target.AdFreeForever = false
	}
	if bookDef, ok := domain.LookupJourneyBook(itemID); ok {
		for i := range target.JourneyBooks {
			if target.JourneyBooks[i].BookID == bookDef.BookID {
				target.JourneyBooks[i].PassOwned = false
			}
		}
		if bookDef.BookID == "book_spring_fortune" {
			target.JourneyPassOwned = false
		}
		syncLegacyJourneyMirror(target)
	}
	// 若当前装备的正是被收回外观，自动回退默认
	if target.EquippedTheme == itemID {
		target.EquippedTheme = "theme_classic"
	}
	if target.EquippedTowerSkin == itemID {
		target.EquippedTowerSkin = "tower_skin_default"
	}
	if target.EquippedLandmarkSkin == itemID {
		target.EquippedLandmarkSkin = ""
	}
	if target.EquippedVehicleSkin == itemID {
		target.EquippedVehicleSkin = ""
	}
	if target.EquippedWeatherSkin == itemID {
		target.EquippedWeatherSkin = ""
	}
	if target.EquippedFormationVfx == itemID {
		target.EquippedFormationVfx = ""
	}
	if target.EquippedCursorSkin == itemID {
		target.EquippedCursorSkin = ""
	}
	target.TotalCombatBonus = 0
	p.persistToDisk()
	return domain.RevokeGiftResponse{
		Ok:             true,
		GiftID:         giftID,
		RevokedItemID:  itemID,
		TargetPlayerID: targetID,
		Message:        fmt.Sprintf("已按渠道拒付规则精准回收受赠项【%s】（0 经济坏账）。", itemID),
	}
}

func (p *ProfileActor) handleConsumeCelebration(m pMsgConsumeCelebration) celebrationConsumeRes {
	prof := p.ensureProfile(m.playerID, m.nickname)
	for i := range prof.CelebrationInventory {
		if prof.CelebrationInventory[i].ItemID == m.itemID && prof.CelebrationInventory[i].Count > 0 {
			prof.CelebrationInventory[i].Count--
			addJourneyXP(prof, 30)
			p.persistToDisk()
			return celebrationConsumeRes{ok: true}
		}
	}
	return celebrationConsumeRes{ok: false, err: "背包中该全城同乐道具不足，请先在雅集外观铺兑换或购买"}
}

func (p *ProfileActor) handleCreditCelebration(m pMsgCreditCelebration) celebrationCreditRes {
	prof := p.ensureProfile(m.playerID, m.nickname)
	remCap := domain.CelebrationWeeklyCoinCap - prof.CelebrationWeeklyCoins
	if remCap < 0 {
		remCap = 0
	}
	granted := m.coins
	if granted > remCap {
		granted = remCap
	}
	if granted > 0 {
		prof.CosmeticCoins += granted
		prof.CelebrationWeeklyCoins += granted
		p.persistToDisk()
	}
	return celebrationCreditRes{granted: granted, used: prof.CelebrationWeeklyCoins, cap: domain.CelebrationWeeklyCoinCap}
}

const profileStoreSchemaVersion = 1

type profileStoreEnvelope struct {
	SchemaVersion int                             `json:"schemaVersion"`
	Profiles      []*domain.PlayerCommerceProfile `json:"profiles"`
}

func decodeProfileList(raw []byte) ([]*domain.PlayerCommerceProfile, error) {
	var env profileStoreEnvelope
	if err := json.Unmarshal(raw, &env); err == nil && (env.SchemaVersion > 0 || env.Profiles != nil) {
		return env.Profiles, nil
	}
	var legacy []*domain.PlayerCommerceProfile
	if err := json.Unmarshal(raw, &legacy); err != nil {
		return nil, err
	}
	return legacy, nil
}

func (p *ProfileActor) loadFromDisk() {
	if p.storePath == "" {
		return
	}
	var list []*domain.PlayerCommerceProfile
	recovered, err := store.ReadFileWithBackup(p.storePath, func(raw []byte) error {
		decoded, decErr := decodeProfileList(raw)
		if decErr != nil {
			return decErr
		}
		list = decoded
		return nil
	})
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("profile_actor event=load_failed path=%s err=%v", p.storePath, err)
		}
		return
	}
	if recovered {
		log.Printf("profile_actor event=recovered_from_backup path=%s", p.storePath)
	}
	for _, prof := range list {
		if prof != nil && prof.PlayerID != "" {
			ensureJourneyBooks(prof)
			p.profiles[prof.PlayerID] = prof
		}
	}
}

func (p *ProfileActor) persistToDisk() {
	if p.storePath == "" {
		return
	}
	list := make([]*domain.PlayerCommerceProfile, 0, len(p.profiles))
	for _, prof := range p.profiles {
		list = append(list, prof)
	}
	raw, err := json.MarshalIndent(profileStoreEnvelope{
		SchemaVersion: profileStoreSchemaVersion,
		Profiles:      list,
	}, "", "  ")
	if err != nil {
		return
	}
	if err := store.WriteFileAtomic(p.storePath, raw); err != nil {
		log.Printf("profile_actor event=persist_failed path=%s err=%v", p.storePath, err)
	}
}

func computeJourneyLevelForBook(def domain.JourneyBookDef, xp int) int {
	lvl := 0
	for _, t := range def.Tiers {
		if xp >= t.RequiredXP {
			lvl = t.Tier
		}
	}
	return lvl
}

func addCelebrationStock(prof *domain.PlayerCommerceProfile, itemID string, delta int) {
	if delta <= 0 {
		return
	}
	for i := range prof.CelebrationInventory {
		if prof.CelebrationInventory[i].ItemID == itemID {
			prof.CelebrationInventory[i].Count += delta
			return
		}
	}
	prof.CelebrationInventory = append(prof.CelebrationInventory, domain.CelebrationStock{ItemID: itemID, Count: delta})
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

func removeString(list *[]string, target string) {
	out := (*list)[:0]
	for _, s := range *list {
		if s != target {
			out = append(out, s)
		}
	}
	*list = out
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

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func cloneProfile(src *domain.PlayerCommerceProfile) domain.PlayerCommerceProfile {
	cp := *src
	cp.TotalCombatBonus = 0
	cp.OwnedItems = append([]string(nil), src.OwnedItems...)
	cp.ClaimedFreeTiers = append([]int(nil), src.ClaimedFreeTiers...)
	cp.ClaimedPassTiers = append([]int(nil), src.ClaimedPassTiers...)
	cp.GiftsReceived = append([]domain.CosmeticGiftRecord(nil), src.GiftsReceived...)
	cp.UnlockedSeasonBadges = append([]string(nil), src.UnlockedSeasonBadges...)
	cp.CelebrationInventory = append([]domain.CelebrationStock(nil), src.CelebrationInventory...)
	if len(src.JourneyBooks) > 0 {
		cp.JourneyBooks = make([]domain.JourneyBookProgress, len(src.JourneyBooks))
		for i, b := range src.JourneyBooks {
			b.ClaimedFreeTiers = append([]int(nil), b.ClaimedFreeTiers...)
			b.ClaimedPassTiers = append([]int(nil), b.ClaimedPassTiers...)
			cp.JourneyBooks[i] = b
		}
	}
	return cp
}
