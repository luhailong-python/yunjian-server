package actor

import (
	"encoding/json"
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"sort"
	"sync"
	"time"

	"city_node/internal/domain"
	"city_node/internal/sim"
	"city_node/internal/store"
)

// Session 表示单个已认证玩家在城池 Actor 中的推送通道（Actor 仅向其只写非阻塞出站队列）
type Session struct {
	SessionID string
	PlayerID  string
	Nickname  string
	AvatarID  string
	CursorX   int
	CursorY   int
	Outbound  chan string
}

type actorMsg interface {
	isActorMsg()
}

type msgJoin struct{ session *Session }
type msgLeave struct {
	sessionID string
	done      chan struct{}
}
type msgPlace struct {
	session *Session
	req     domain.PlaceBuildingPayload
}
type msgPlaceZone struct {
	session *Session
	req     domain.PlaceZonePayload
}
type msgPlaceUnderground struct {
	session *Session
	req     domain.PlaceUndergroundPayload
}
type msgEditTerrain struct {
	session *Session
	req     domain.EditTerrainPayload
}
type msgBulldoze struct {
	session *Session
	req     domain.BulldozePayload
}
type msgSetBudget struct {
	session *Session
	req     domain.SetBudgetPayload
}
type msgTriggerDisaster struct {
	session *Session
	req     domain.TriggerDisasterPayload
}
type msgDispatchEmergency struct {
	session *Session
	req     domain.DispatchEmergencyPayload
}
type msgSetMemberRole struct {
	session *Session
	req     domain.SetMemberRolePayload
}
type msgSetOpenBuild struct {
	session *Session
	req     domain.SetOpenBuildPayload
}
type msgUpdateAvatar struct {
	session  *Session
	avatarID string
}
type msgCursorMove struct {
	session *Session
	x, y    int
}
type msgAdjustTreasury struct {
	delta     int64
	minAfter  int64
	bonusType string
	bonusAmt  int
	honorAdd  int
	newsTitle string
	newsBody  string
	newsIllus string
	reply     chan treasuryResult
}
type treasuryResult struct {
	ok         bool
	errMsg     string
	newBalance int64
	newHonor   int
}
type msgNeighborAid struct {
	fromCityName string
	helperName   string
	silverGift   int64
	reply        chan neighborAidResult
}
type neighborAidResult struct {
	extinguished int
}
type msgNeighborCharm struct {
	fromCityName string
	visitorName  string
	greeting     string
	reply        chan neighborCharmResult
}
type neighborCharmResult struct {
	charmCount  int
	silverBonus int64
}
type msgMarkSocial struct{ done chan struct{} }
type msgSetSharedTheme struct{ themeID string }
type msgBroadcastCelebration struct {
	ev   domain.CityCelebrationEvent
	done chan struct{}
}
type msgQuickRepair struct {
	reply chan int
}
type msgDefenseSettle struct {
	req   domain.DefenseSettleRequest
	reply chan domain.DefenseSettleResponse
}
type msgForceTick struct{ done chan struct{} }
type msgChat struct {
	session *Session
	text    string
}
type msgQuickEmote struct {
	session *Session
	emoteID string
}
type msgSummary struct{ reply chan domain.CitySummary }
type msgSnapshot struct{ reply chan domain.CitySnapshot }
type msgStop struct{ done chan struct{} }

func (msgJoin) isActorMsg()              {}
func (msgLeave) isActorMsg()             {}
func (msgPlace) isActorMsg()             {}
func (msgPlaceZone) isActorMsg()         {}
func (msgPlaceUnderground) isActorMsg()  {}
func (msgEditTerrain) isActorMsg()       {}
func (msgBulldoze) isActorMsg()          {}
func (msgSetBudget) isActorMsg()         {}
func (msgTriggerDisaster) isActorMsg()   {}
func (msgDispatchEmergency) isActorMsg() {}
func (msgSetMemberRole) isActorMsg()     {}
func (msgSetOpenBuild) isActorMsg()      {}
func (msgUpdateAvatar) isActorMsg()      {}
func (msgCursorMove) isActorMsg()        {}
func (msgAdjustTreasury) isActorMsg()    {}
func (msgNeighborAid) isActorMsg()       {}
func (msgNeighborCharm) isActorMsg()     {}
func (msgMarkSocial) isActorMsg()           {}
func (msgSetSharedTheme) isActorMsg()       {}
func (msgBroadcastCelebration) isActorMsg() {}
func (msgQuickRepair) isActorMsg()          {}
func (msgDefenseSettle) isActorMsg()        {}
func (msgForceTick) isActorMsg()         {}
func (msgChat) isActorMsg()              {}
func (msgQuickEmote) isActorMsg()        {}
func (msgSummary) isActorMsg()           {}
func (msgSnapshot) isActorMsg()          {}
func (msgStop) isActorMsg()              {}

// CityActor 遵循 Actor 模型：每座城池独立协程串行消费消息、状态私有、广播不可变 JSON 帧
type CityActor struct {
	cityID       string
	inbox        chan actorMsg
	stopped      chan struct{}
	stopOnce     sync.Once
	store        store.CityStore
	tickInterval time.Duration

	// 以下字段严格归 Actor 单协程私有，外部禁止直接访问
	name             string
	ownerID          string
	ownerName        string
	width            int
	height           int
	openBuild        bool
	honor            int
	mapX             float64
	mapY             float64
	stats            domain.CityStats
	terrain          map[[2]int]domain.TileCell
	zones            map[[2]int]domain.ZoneCell
	underground      map[[2]int]domain.UndergroundCell
	buildings        map[string]domain.BuildingInstance
	occupancy        map[[2]int]string
	disasters           map[string]domain.DisasterInstance
	members             map[string]domain.CityMember
	settledMatches      map[string]bool
	charmCount          int
	sharedThemeID       string
	unlockedLandmarks   map[string]bool
	completedMilestones map[string]bool
	hasSocialAction     bool
	hasDefenseVictory   bool
	recentNews          []domain.NewsEvent
	sessions            map[string]*Session
	milestonePop500           bool
	milestonePop1000          bool
	milestoneProsperousStreet bool
	seq                       int64
	dirty               bool
}

func NewCityActor(snap domain.CitySnapshot, st store.CityStore, tickInterval time.Duration) *CityActor {
	if tickInterval <= 0 {
		tickInterval = 3 * time.Second
	}
	w, h := snap.Width, snap.Height
	if w < 8 || w > 128 {
		w = 24
	}
	if h < 8 || h > 128 {
		h = 24
	}
	if snap.Stats.Budget.TaxResidential == 0 && snap.Stats.Budget.TaxCommercial == 0 && snap.Stats.Budget.TaxIndustrial == 0 && snap.Stats.Budget.FundingServices == 0 {
		snap.Stats.Budget = domain.BudgetPolicy{
			TaxResidential:   7,
			TaxCommercial:    7,
			TaxIndustrial:    7,
			FundingServices:  100,
			FundingTransport: 100,
		}
	}
	mapX, mapY := snap.MapX, snap.MapY
	if mapX <= 0 || mapY <= 0 {
		mapX, mapY = worldMapSlot(0)
	}
	openBuild := snap.OpenBuild
	if snap.OwnerID == "system" && len(snap.Members) == 0 {
		openBuild = true
	}
	a := &CityActor{
		cityID:         snap.CityID,
		inbox:          make(chan actorMsg, 256),
		stopped:        make(chan struct{}),
		store:          st,
		tickInterval:   tickInterval,
		name:           snap.Name,
		ownerID:        snap.OwnerID,
		ownerName:      snap.OwnerName,
		width:          w,
		height:         h,
		openBuild:      openBuild,
		honor:          snap.Honor,
		mapX:           mapX,
		mapY:           mapY,
		stats:          snap.Stats,
		terrain:        make(map[[2]int]domain.TileCell, len(snap.TerrainOverrides)),
		zones:          make(map[[2]int]domain.ZoneCell, len(snap.Zones)),
		underground:    make(map[[2]int]domain.UndergroundCell, len(snap.Underground)),
		buildings:      make(map[string]domain.BuildingInstance, len(snap.Buildings)),
		occupancy:      make(map[[2]int]string, len(snap.Buildings)*2),
		disasters:           make(map[string]domain.DisasterInstance, len(snap.Disasters)),
		members:             make(map[string]domain.CityMember, len(snap.Members)+1),
		settledMatches:      make(map[string]bool, len(snap.SettledMatches)),
		charmCount:          snap.CharmCount,
		sharedThemeID:       snap.SharedThemeID,
		unlockedLandmarks:   make(map[string]bool, len(snap.UnlockedLandmarks)),
		completedMilestones: make(map[string]bool, len(snap.CompletedMilestones)),
		hasSocialAction:     snap.HasSocialAction,
		hasDefenseVictory:   snap.HasDefenseVictory,
		recentNews:          append([]domain.NewsEvent(nil), snap.RecentNews...),
		sessions:            make(map[string]*Session),
	}
	if a.sharedThemeID == "" {
		a.sharedThemeID = "theme_spring_festival"
	}
	for _, lm := range snap.UnlockedLandmarks {
		if lm != "" {
			a.unlockedLandmarks[lm] = true
		}
	}
	for _, ms := range snap.CompletedMilestones {
		if ms != "" {
			a.completedMilestones[ms] = true
		}
	}
	if snap.OwnerID != "" && snap.OwnerID != "system" {
		a.members[snap.OwnerID] = domain.CityMember{
			PlayerID: snap.OwnerID,
			Nickname: snap.OwnerName,
			Role:     "owner",
			AvatarID: "avatar_01",
		}
	}
	for _, m := range snap.Members {
		if m.PlayerID != "" {
			a.members[m.PlayerID] = m
		}
	}
	for _, mid := range snap.SettledMatches {
		a.settledMatches[mid] = true
	}
	for _, t := range snap.TerrainOverrides {
		a.terrain[[2]int{t.X, t.Y}] = t
	}
	for _, z := range snap.Zones {
		a.zones[[2]int{z.X, z.Y}] = z
	}
	for _, u := range snap.Underground {
		a.underground[[2]int{u.X, u.Y}] = u
	}
	for _, b := range snap.Buildings {
		a.registerBuilding(b)
	}
	for _, d := range snap.Disasters {
		a.disasters[d.DisasterID] = d
	}
	a.recomputeAllAutoTiles()
	a.recomputeUtilitiesAndStats()
	a.evaluateMilestones(false)
	go a.loop()
	return a
}

func (a *CityActor) send(msg actorMsg) bool {
	select {
	case a.inbox <- msg:
		return true
	case <-a.stopped:
		return false
	}
}

func (a *CityActor) Join(s *Session) { a.send(msgJoin{session: s}) }
func (a *CityActor) Leave(sessionID string) {
	done := make(chan struct{})
	if a.send(msgLeave{sessionID: sessionID, done: done}) {
		select {
		case <-done:
		case <-a.stopped:
		}
	}
}
func (a *CityActor) PlaceBuilding(s *Session, r domain.PlaceBuildingPayload) { a.send(msgPlace{session: s, req: r}) }
func (a *CityActor) PlaceZone(s *Session, r domain.PlaceZonePayload)       { a.send(msgPlaceZone{session: s, req: r}) }
func (a *CityActor) PlaceUnderground(s *Session, r domain.PlaceUndergroundPayload) {
	a.send(msgPlaceUnderground{session: s, req: r})
}
func (a *CityActor) EditTerrain(s *Session, r domain.EditTerrainPayload)   { a.send(msgEditTerrain{session: s, req: r}) }
func (a *CityActor) Bulldoze(s *Session, r domain.BulldozePayload)         { a.send(msgBulldoze{session: s, req: r}) }
func (a *CityActor) SetBudget(s *Session, r domain.SetBudgetPayload)       { a.send(msgSetBudget{session: s, req: r}) }
func (a *CityActor) TriggerDisaster(s *Session, r domain.TriggerDisasterPayload) {
	a.send(msgTriggerDisaster{session: s, req: r})
}
func (a *CityActor) DispatchEmergency(s *Session, r domain.DispatchEmergencyPayload) {
	a.send(msgDispatchEmergency{session: s, req: r})
}
func (a *CityActor) SetMemberRole(s *Session, r domain.SetMemberRolePayload) {
	a.send(msgSetMemberRole{session: s, req: r})
}
func (a *CityActor) SetOpenBuild(s *Session, r domain.SetOpenBuildPayload) {
	a.send(msgSetOpenBuild{session: s, req: r})
}
func (a *CityActor) UpdateAvatar(s *Session, avatarID string) {
	a.send(msgUpdateAvatar{session: s, avatarID: avatarID})
}
func (a *CityActor) CursorMove(s *Session, x, y int) {
	a.send(msgCursorMove{session: s, x: x, y: y})
}
func (a *CityActor) Chat(s *Session, text string) { a.send(msgChat{session: s, text: text}) }
func (a *CityActor) QuickEmote(s *Session, emoteID string) {
	a.send(msgQuickEmote{session: s, emoteID: emoteID})
}

// AdjustTreasury 供 RegionWorldActor 原子执行跨城交易/驰援的国库划拨与荣誉发放
func (a *CityActor) AdjustTreasury(delta, minAfter int64, honorAdd int, newsTitle, newsBody, newsIllus string) (bool, string, int64, int) {
	ch := make(chan treasuryResult, 1)
	if !a.send(msgAdjustTreasury{
		delta:     delta,
		minAfter:  minAfter,
		honorAdd:  honorAdd,
		newsTitle: newsTitle,
		newsBody:  newsBody,
		newsIllus: newsIllus,
		reply:     ch,
	}) {
		return false, "city offline", 0, 0
	}
	select {
	case r := <-ch:
		return r.ok, r.errMsg, r.newBalance, r.newHonor
	case <-a.stopped:
		return false, "city stopped", 0, 0
	}
}

// ApplyNeighborAid 供 RegionWorldActor 触发邻城灾情驰援（扑灭本城灾害并接收赈济银两）
func (a *CityActor) ApplyNeighborAid(fromCityName, helperName string, silverGift int64) int {
	ch := make(chan neighborAidResult, 1)
	if !a.send(msgNeighborAid{fromCityName: fromCityName, helperName: helperName, silverGift: silverGift, reply: ch}) {
		return 0
	}
	select {
	case r := <-ch:
		return r.extinguished
	case <-a.stopped:
		return 0
	}
}

// ApplyNeighborCharm 供 RegionWorldActor 触发邻城串门贴招财符轻互动
func (a *CityActor) ApplyNeighborCharm(fromCityName, visitorName, greeting string) (int, int64) {
	ch := make(chan neighborCharmResult, 1)
	if !a.send(msgNeighborCharm{fromCityName: fromCityName, visitorName: visitorName, greeting: greeting, reply: ch}) {
		return 0, 0
	}
	select {
	case r := <-ch:
		return r.charmCount, r.silverBonus
	case <-a.stopped:
		return 0, 0
	}
}

// MarkSocialAction 标记本城已完成一次跨城商贸/驰援/贴招财符互动，推动一次性城主里程碑
func (a *CityActor) MarkSocialAction() {
	done := make(chan struct{})
	if a.send(msgMarkSocial{done: done}) {
		select {
		case <-done:
		case <-a.stopped:
		}
	}
}

// SetSharedTheme 同步城主开启的多人同房共享视觉主题（0 数值加成）
func (a *CityActor) SetSharedTheme(themeID string) {
	a.send(msgSetSharedTheme{themeID: themeID})
}

// ApplyDefenseSettlement 供独立战斗服 defense_node 幂等回调战果与奖励
func (a *CityActor) ApplyDefenseSettlement(req domain.DefenseSettleRequest) domain.DefenseSettleResponse {
	ch := make(chan domain.DefenseSettleResponse, 1)
	if !a.send(msgDefenseSettle{req: req, reply: ch}) {
		return domain.DefenseSettleResponse{Ok: false, Error: "city offline"}
	}
	select {
	case r := <-ch:
		return r
	case <-a.stopped:
		return domain.DefenseSettleResponse{Ok: false, Error: "city stopped"}
	}
}

// ForceTick 供自动化测试确定性推进一次城池模拟 Tick
func (a *CityActor) ForceTick() {
	done := make(chan struct{})
	if a.send(msgForceTick{done: done}) {
		select {
		case <-done:
		case <-a.stopped:
		}
	}
}

func (a *CityActor) Summary() domain.CitySummary {
	ch := make(chan domain.CitySummary, 1)
	if !a.send(msgSummary{reply: ch}) {
		return domain.CitySummary{CityID: a.cityID}
	}
	select {
	case v := <-ch:
		return v
	case <-a.stopped:
		return domain.CitySummary{CityID: a.cityID}
	}
}

func (a *CityActor) Snapshot() domain.CitySnapshot {
	ch := make(chan domain.CitySnapshot, 1)
	if !a.send(msgSnapshot{reply: ch}) {
		return domain.CitySnapshot{CityID: a.cityID}
	}
	select {
	case v := <-ch:
		return v
	case <-a.stopped:
		return domain.CitySnapshot{CityID: a.cityID}
	}
}

func (a *CityActor) BroadcastCelebration(ev domain.CityCelebrationEvent) {
	done := make(chan struct{})
	if a.send(msgBroadcastCelebration{ev: ev, done: done}) {
		select {
		case <-done:
		case <-a.stopped:
		}
	}
}

func (a *CityActor) ApplyQuickRepair() int {
	ch := make(chan int, 1)
	if !a.send(msgQuickRepair{reply: ch}) {
		return 0
	}
	select {
	case n := <-ch:
		return n
	case <-a.stopped:
		return 0
	}
}

// Stop 幂等停止 Actor 协程（多次调用或关机期并发 Leave 均安全无死锁）
func (a *CityActor) Stop() {
	a.stopOnce.Do(func() {
		done := make(chan struct{})
		select {
		case a.inbox <- msgStop{done: done}:
			<-done
		case <-a.stopped:
		}
	})
}

func (a *CityActor) loop() {
	defer close(a.stopped)
	ticker := time.NewTicker(a.tickInterval)
	defer ticker.Stop()

	for {
		select {
		case raw := <-a.inbox:
			switch m := raw.(type) {
			case msgJoin:
				a.handleJoin(m.session)
			case msgLeave:
				a.handleLeave(m.sessionID)
				if m.done != nil {
					close(m.done)
				}
			case msgPlace:
				a.handlePlace(m.session, m.req)
			case msgPlaceZone:
				a.handlePlaceZone(m.session, m.req)
			case msgPlaceUnderground:
				a.handlePlaceUnderground(m.session, m.req)
			case msgEditTerrain:
				a.handleEditTerrain(m.session, m.req)
			case msgBulldoze:
				a.handleBulldoze(m.session, m.req)
			case msgSetBudget:
				a.handleSetBudget(m.session, m.req)
			case msgTriggerDisaster:
				a.handleTriggerDisaster(m.session, m.req)
			case msgDispatchEmergency:
				a.handleDispatchEmergency(m.session, m.req)
			case msgSetMemberRole:
				a.handleSetMemberRole(m.session, m.req)
			case msgSetOpenBuild:
				a.handleSetOpenBuild(m.session, m.req)
			case msgUpdateAvatar:
				a.handleUpdateAvatar(m.session, m.avatarID)
			case msgCursorMove:
				a.handleCursorMove(m.session, m.x, m.y)
			case msgAdjustTreasury:
				m.reply <- a.handleAdjustTreasury(m)
			case msgNeighborAid:
				m.reply <- a.handleNeighborAid(m)
			case msgNeighborCharm:
				m.reply <- a.handleNeighborCharm(m)
			case msgMarkSocial:
				a.hasSocialAction = true
				a.evaluateMilestones(true)
				a.dirty = true
				a.persistIfDirty()
				close(m.done)
			case msgSetSharedTheme:
				if strings.TrimSpace(m.themeID) != "" {
					a.sharedThemeID = strings.TrimSpace(m.themeID)
					a.dirty = true
					a.persistIfDirty()
				}
			case msgBroadcastCelebration:
				a.publishNews(
					"全城同乐："+m.ev.Label,
					fmt.Sprintf("城主【%s】在《%s》燃放《%s》：「%s」——在场道友点击可沾喜气领 %d 两与 %d 纪念币！",
						m.ev.HostName, a.name, m.ev.Label, m.ev.Greeting, m.ev.SilverReward, m.ev.CoinReward),
					"illustration-401",
				)
				a.broadcast("city_celebration", m.ev)
				a.dirty = true
				a.persistIfDirty()
				close(m.done)
			case msgQuickRepair:
				ext := len(a.disasters)
				if ext > 0 {
					a.disasters = make(map[string]domain.DisasterInstance)
					a.broadcast("disasters_updated", domain.DisastersUpdatedPayload{Disasters: a.listDisasters()})
				}
				a.stats.Treasury += 500
				a.publishNews("灾后一键快修完成", fmt.Sprintf("《%s》完成应急抢修（清除 %d 处灾情，拨付修缮款 500 两）。", a.name, ext), "illustration-recovery")
				a.dirty = true
				a.persistIfDirty()
				a.broadcast("city_tick", a.stats)
				m.reply <- ext
			case msgDefenseSettle:
				m.reply <- a.handleDefenseSettle(m.req)
			case msgForceTick:
				a.handleTick(true)
				close(m.done)
			case msgChat:
				a.handleChat(m.session, m.text)
			case msgQuickEmote:
				a.handleQuickEmote(m.session, m.emoteID)
			case msgSummary:
				m.reply <- a.buildSummary()
			case msgSnapshot:
				m.reply <- a.buildSnapshot()
			case msgStop:
				a.persistIfDirty()
				close(m.done)
				return
			}
		case <-ticker.C:
			a.handleTick(false)
		}
	}
}

func (a *CityActor) roleOf(playerID string) string {
	if playerID == "" {
		return "visitor"
	}
	if a.ownerID == playerID {
		return "owner"
	}
	if a.openBuild || a.ownerID == "system" {
		return "builder"
	}
	if m, ok := a.members[playerID]; ok && m.Role != "" {
		return m.Role
	}
	return "visitor"
}

func (a *CityActor) requireEditor(s *Session) bool {
	if s == nil {
		return false
	}
	role := a.roleOf(s.PlayerID)
	if role == "owner" || role == "builder" {
		return true
	}
	a.sendError(s, "FORBIDDEN_VISITOR", "当前为访客只读模式，需主城主授权协理或开启「开放共建」后才可编辑")
	return false
}

func (a *CityActor) buildMembersList() []domain.CityMember {
	out := make([]domain.CityMember, 0, len(a.members))
	for _, m := range a.members {
		out = append(out, m)
	}
	return out
}

func (a *CityActor) buildOnlineRoster() []domain.OnlinePlayer {
	out := make([]domain.OnlinePlayer, 0, len(a.sessions))
	for _, s := range a.sessions {
		av := s.AvatarID
		if av == "" {
			av = "avatar_01"
		}
		out = append(out, domain.OnlinePlayer{
			PlayerID: s.PlayerID,
			Nickname: s.Nickname,
			Role:     a.roleOf(s.PlayerID),
			AvatarID: av,
			CursorX:  s.CursorX,
			CursorY:  s.CursorY,
		})
	}
	return out
}

func (a *CityActor) broadcastRoster() {
	a.broadcast("roster_updated", domain.RosterUpdatedPayload{
		OpenBuild:    a.openBuild,
		Members:      a.buildMembersList(),
		OnlineRoster: a.buildOnlineRoster(),
	})
}

func (a *CityActor) handleJoin(s *Session) {
	if s.AvatarID == "" {
		s.AvatarID = "avatar_01"
	}
	a.sessions[s.SessionID] = s
	if s.PlayerID != "" {
		if existing, ok := a.members[s.PlayerID]; ok {
			existing.Nickname = s.Nickname
			existing.AvatarID = s.AvatarID
			a.members[s.PlayerID] = existing
		} else {
			a.members[s.PlayerID] = domain.CityMember{
				PlayerID: s.PlayerID,
				Nickname: s.Nickname,
				Role:     a.roleOf(s.PlayerID),
				AvatarID: s.AvatarID,
			}
		}
	}
	a.stats.OnlinePlayers = len(a.sessions)
	a.sendTo(s, "city_snapshot", a.buildSnapshot())
	a.broadcast("player_presence", domain.PresencePayload{
		OnlinePlayers: len(a.sessions),
		PlayerName:    s.Nickname,
		AvatarID:      s.AvatarID,
		Action:        "joined",
	})
	a.broadcastRoster()
	log.Printf("city_actor city_id=%s event=player_joined player_id=%s role=%s online=%d", a.cityID, s.PlayerID, a.roleOf(s.PlayerID), len(a.sessions))
}

func (a *CityActor) handleLeave(sessionID string) {
	s, ok := a.sessions[sessionID]
	if !ok {
		return
	}
	delete(a.sessions, sessionID)
	a.stats.OnlinePlayers = len(a.sessions)
	a.broadcast("player_presence", domain.PresencePayload{
		OnlinePlayers: len(a.sessions),
		PlayerName:    s.Nickname,
		AvatarID:      s.AvatarID,
		Action:        "left",
	})
	a.broadcastRoster()
	a.persistIfDirty()
	log.Printf("city_actor city_id=%s event=player_left player_id=%s online=%d", a.cityID, s.PlayerID, len(a.sessions))
}

func (a *CityActor) handlePlace(s *Session, req domain.PlaceBuildingPayload) {
	if !a.requireEditor(s) {
		return
	}
	rule, ok := domain.LookupBuildingRule(req.AssetID, req.W, req.H)
	if !ok {
		a.sendError(s, "INVALID_ASSET", "unknown building asset id")
		return
	}
	if !a.canPlace(req.X, req.Y, rule.FootprintW, rule.FootprintH) {
		a.sendError(s, "OCCUPIED", "target tiles are out of bounds, water, or already occupied")
		return
	}
	if a.stats.Treasury < rule.BuildCost {
		a.sendError(s, "INSUFFICIENT_TREASURY", fmt.Sprintf("need %d treasury, current %d", rule.BuildCost, a.stats.Treasury))
		return
	}

	a.seq++
	inst := domain.BuildingInstance{
		InstanceID:  fmt.Sprintf("b_%s_%d_%d", a.cityID, time.Now().UnixMilli(), a.seq),
		AssetID:     rule.AssetID,
		X:           req.X,
		Y:           req.Y,
		W:           rule.FootprintW,
		H:           rule.FootprintH,
		OwnerID:     s.PlayerID,
		OwnerName:   s.Nickname,
		BuiltAtUnix: time.Now().Unix(),
	}
	a.stats.Treasury -= rule.BuildCost
	a.registerBuilding(inst)

	// 自动拼接四方向路网与输电线（并刷新受影响的 4 个相邻格）
	var neighborUpdates []domain.BuildingInstance
	if sim.IsRoadAsset(inst.AssetID) {
		inst, neighborUpdates = a.retileNetworkAround(inst.InstanceID, sim.IsRoadAsset, sim.ResolveRoadAsset)
	} else if sim.IsPowerLineAsset(inst.AssetID) {
		inst, neighborUpdates = a.retileNetworkAround(inst.InstanceID, sim.IsPowerLineAsset, sim.ResolvePowerLineAsset)
	}

	a.recomputeUtilitiesAndStats()
	a.evaluateMilestones(true)
	inst = a.buildings[inst.InstanceID]
	a.dirty = true
	a.persistIfDirty()

	a.broadcast("building_placed", inst)
	if len(neighborUpdates) > 0 {
		a.broadcast("buildings_updated", domain.BuildingsUpdatedPayload{Updated: neighborUpdates})
	}
	a.broadcast("city_tick", a.stats)
}

func (a *CityActor) handlePlaceZone(s *Session, req domain.PlaceZonePayload) {
	if !a.requireEditor(s) {
		return
	}
	if req.X < 0 || req.Y < 0 || req.X >= a.width || req.Y >= a.height {
		a.sendError(s, "OUT_OF_BOUNDS", "zone out of map bounds")
		return
	}
	if a.isWaterTile(req.X, req.Y) {
		a.sendError(s, "WATER_TILE", "cannot zone water tiles")
		return
	}
	if !strings.HasPrefix(strings.ToLower(req.ZoneID), "zone-") {
		a.sendError(s, "INVALID_ZONE", "invalid zone id")
		return
	}
	const zoneCost int64 = 25
	if a.stats.Treasury < zoneCost {
		a.sendError(s, "INSUFFICIENT_TREASURY", "insufficient treasury for zoning")
		return
	}
	a.stats.Treasury -= zoneCost
	z := domain.ZoneCell{X: req.X, Y: req.Y, ZoneID: strings.ToLower(req.ZoneID)}
	a.zones[[2]int{req.X, req.Y}] = z
	a.dirty = true
	a.persistIfDirty()

	a.broadcast("zone_updated", domain.ZoneUpdatedPayload{Zone: z, Removed: false})
	a.broadcast("city_tick", a.stats)
}

func (a *CityActor) handlePlaceUnderground(s *Session, req domain.PlaceUndergroundPayload) {
	if !a.requireEditor(s) {
		return
	}
	if req.X < 0 || req.Y < 0 || req.X >= a.width || req.Y >= a.height {
		a.sendError(s, "OUT_OF_BOUNDS", "underground tile out of bounds")
		return
	}
	const pipeCost int64 = 15
	if a.stats.Treasury < pipeCost {
		a.sendError(s, "INSUFFICIENT_TREASURY", "insufficient treasury for water pipe")
		return
	}
	k := [2]int{req.X, req.Y}
	if _, exists := a.underground[k]; exists {
		return
	}
	a.stats.Treasury -= pipeCost
	a.underground[k] = domain.UndergroundCell{X: req.X, Y: req.Y, AssetID: "xund-10"}
	updated := a.retilePipesAround(req.X, req.Y)
	a.recomputeUtilitiesAndStats()
	// 更新通水后的最新状态
	for i := range updated {
		if latest, ok := a.underground[[2]int{updated[i].X, updated[i].Y}]; ok {
			updated[i] = latest
		}
	}
	a.dirty = true
	a.persistIfDirty()

	a.broadcast("underground_updated", domain.UndergroundUpdatedPayload{Updated: updated})
	a.broadcast("city_tick", a.stats)
}

func (a *CityActor) handleEditTerrain(s *Session, req domain.EditTerrainPayload) {
	if !a.requireEditor(s) {
		return
	}
	if req.X < 0 || req.Y < 0 || req.X >= a.width || req.Y >= a.height {
		a.sendError(s, "OUT_OF_BOUNDS", "terrain tile out of bounds")
		return
	}
	k := [2]int{req.X, req.Y}
	if a.occupancy[k] != "" {
		a.sendError(s, "OCCUPIED", "bulldoze building before editing terrain")
		return
	}
	const editCost int64 = 30
	if a.stats.Treasury < editCost {
		a.sendError(s, "INSUFFICIENT_TREASURY", "insufficient treasury for terrain edit")
		return
	}
	cur, ok := a.terrain[k]
	if !ok {
		cur = domain.TileCell{X: req.X, Y: req.Y, TerrainID: "xter-00", Elevation: 0}
	}
	switch strings.ToLower(req.Action) {
	case "raise":
		if cur.Elevation < 3 {
			cur.Elevation++
			cur.TerrainID = "xter-00"
		}
	case "lower":
		if cur.Elevation > 0 {
			cur.Elevation--
		}
	case "water":
		cur.Elevation = 0
		cur.TerrainID = "xter-10"
		delete(a.zones, k)
	case "land":
		cur.TerrainID = "xter-00"
	default:
		a.sendError(s, "INVALID_ACTION", "unknown terrain action")
		return
	}
	a.stats.Treasury -= editCost
	a.terrain[k] = cur
	a.recomputeUtilitiesAndStats()
	a.dirty = true
	a.persistIfDirty()

	a.broadcast("terrain_updated", domain.TerrainUpdatedPayload{Tile: cur})
	a.broadcast("city_tick", a.stats)
}

func (a *CityActor) handleBulldoze(s *Session, req domain.BulldozePayload) {
	if !a.requireEditor(s) {
		return
	}
	k := [2]int{req.X, req.Y}
	if req.Underground {
		if _, ok := a.underground[k]; !ok {
			a.sendError(s, "EMPTY_TILE", "no underground pipe at target tile")
			return
		}
		delete(a.underground, k)
		updated := a.retilePipesAround(req.X, req.Y)
		a.recomputeUtilitiesAndStats()
		a.dirty = true
		a.persistIfDirty()
		a.broadcast("underground_updated", domain.UndergroundUpdatedPayload{
			Updated: updated,
			Removed: []domain.Coord{{X: req.X, Y: req.Y}},
		})
		a.broadcast("city_tick", a.stats)
		return
	}

	instID, ok := a.occupancy[k]
	if !ok || instID == "" {
		// 若地表无建筑但有规划分区，则清除分区
		if z, hasZone := a.zones[k]; hasZone {
			delete(a.zones, k)
			a.dirty = true
			a.persistIfDirty()
			a.broadcast("zone_updated", domain.ZoneUpdatedPayload{Zone: z, Removed: true})
			return
		}
		a.sendError(s, "EMPTY_TILE", "no building or zone at target tile")
		return
	}
	if b, exists := a.buildings[instID]; exists && b.OwnerID != "zone_growth" {
		if rule, ruleOk := domain.LookupBuildingRule(b.AssetID, b.W, b.H); ruleOk && rule.BuildCost > 0 {
			a.stats.Treasury += (rule.BuildCost * 30) / 100
		}
	}
	b, exists := a.buildings[instID]
	if !exists {
		delete(a.occupancy, k)
		return
	}
	wasRoad := sim.IsRoadAsset(b.AssetID)
	wasPower := sim.IsPowerLineAsset(b.AssetID)

	for dx := 0; dx < maxInt(1, b.W); dx++ {
		for dy := 0; dy < maxInt(1, b.H); dy++ {
			cell := [2]int{b.X + dx, b.Y + dy}
			if a.occupancy[cell] == instID {
				delete(a.occupancy, cell)
			}
		}
	}
	delete(a.buildings, instID)

	var neighborUpdates []domain.BuildingInstance
	if wasRoad {
		neighborUpdates = a.retileNeighborsOnly(b.X, b.Y, sim.IsRoadAsset, sim.ResolveRoadAsset)
	} else if wasPower {
		neighborUpdates = a.retileNeighborsOnly(b.X, b.Y, sim.IsPowerLineAsset, sim.ResolvePowerLineAsset)
	}

	a.recomputeUtilitiesAndStats()
	a.dirty = true
	a.persistIfDirty()

	a.broadcast("building_removed", domain.BuildingRemovedPayload{
		InstanceID:   instID,
		X:            req.X,
		Y:            req.Y,
		OperatorName: s.Nickname,
	})
	if len(neighborUpdates) > 0 {
		a.broadcast("buildings_updated", domain.BuildingsUpdatedPayload{Updated: neighborUpdates})
	}
	a.broadcast("city_tick", a.stats)
}

func (a *CityActor) handleSetBudget(s *Session, req domain.SetBudgetPayload) {
	if !a.requireEditor(s) {
		return
	}
	b := a.stats.Budget
	b.TaxResidential = clampInt(req.TaxResidential, 0, 20)
	b.TaxCommercial = clampInt(req.TaxCommercial, 0, 20)
	b.TaxIndustrial = clampInt(req.TaxIndustrial, 0, 20)
	if req.FundingServices >= 0 {
		b.FundingServices = clampInt(req.FundingServices, 0, 100)
	}
	if req.FundingTransport >= 0 {
		b.FundingTransport = clampInt(req.FundingTransport, 0, 100)
	}
	switch strings.ToLower(req.BondAction) {
	case "issue":
		if b.BondDebt < 100000 {
			b.BondDebt += 10000
			a.stats.Treasury += 10000
			a.publishNews("发行云间市政仙券", fmt.Sprintf("城主 %s 发行 10,000 两市政债券以资助城建工程。", s.Nickname), "illustration-planning")
		}
	case "repay":
		if b.BondDebt >= 10000 && a.stats.Treasury >= 10000 {
			b.BondDebt -= 10000
			a.stats.Treasury -= 10000
		}
	}
	a.stats.Budget = b
	a.recomputeUtilitiesAndStats()
	a.dirty = true
	a.persistIfDirty()
	a.broadcast("city_tick", a.stats)
}

func (a *CityActor) handleTriggerDisaster(s *Session, req domain.TriggerDisasterPayload) {
	if !a.requireEditor(s) {
		return
	}
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if kind != "fire" && kind != "tornado" {
		kind = "fire"
	}
	x := clampInt(req.X, 0, a.width-1)
	y := clampInt(req.Y, 0, a.height-1)
	a.seq++
	d := domain.DisasterInstance{
		DisasterID: fmt.Sprintf("dis_%d_%d", time.Now().UnixMilli(), a.seq),
		Kind:       kind,
		X:          x,
		Y:          y,
		TTLTicks:   10,
	}
	a.disasters[d.DisasterID] = d
	a.dirty = true

	if kind == "fire" {
		a.publishNews("城内火警速报", fmt.Sprintf("坐标 (%d,%d) 突发火情！请尽快调度消防救灾。", x, y), "illustration-404")
	} else {
		a.publishNews("灵风异象预警", fmt.Sprintf("坐标 (%d,%d) 出现强旋风过境，请市民注意避险！", x, y), "illustration-405")
	}
	a.broadcast("disasters_updated", domain.DisastersUpdatedPayload{Disasters: a.listDisasters()})
}

func (a *CityActor) handleDispatchEmergency(s *Session, req domain.DispatchEmergencyPayload) {
	cleared := 0
	for id, d := range a.disasters {
		if absInt(d.X-req.X)+absInt(d.Y-req.Y) <= 3 {
			delete(a.disasters, id)
			cleared++
		}
	}
	if cleared > 0 {
		a.dirty = true
		a.publishNews("救灾捷报", fmt.Sprintf("城主 %s 紧急派遣救灾队抵达 (%d,%d)，成功平息 %d 处灾情！", s.Nickname, req.X, req.Y, cleared), "illustration-recovery")
		a.broadcast("disasters_updated", domain.DisastersUpdatedPayload{Disasters: a.listDisasters()})
	} else {
		a.sendError(s, "NO_DISASTER_NEARBY", "no active disaster within dispatch radius")
	}
}

func (a *CityActor) handleChat(s *Session, text string) {
	if len(text) == 0 {
		return
	}
	if len(text) > 512 {
		text = text[:512]
	}
	a.broadcast("chat_broadcast", domain.ChatPayload{
		SenderID:   s.PlayerID,
		SenderName: s.Nickname,
		AvatarID:   s.AvatarID,
		Text:       text,
		SentAtUnix: time.Now().Unix(),
	})
}

func (a *CityActor) handleQuickEmote(s *Session, emoteID string) {
	labels := map[string]string{
		"fortune":       "招财进宝，岁岁长安！",
		"cheer":         "齐心共筑云间仙城！",
		"thunder_water": "水雷联动，护城大阵起！",
		"salute":        "拱手纳福，大吉大利！",
	}
	id := strings.ToLower(strings.TrimSpace(emoteID))
	lbl, ok := labels[id]
	if !ok {
		id = "fortune"
		lbl = labels[id]
	}
	a.broadcast("emote_broadcast", domain.QuickEmotePayload{
		SenderID:   s.PlayerID,
		SenderName: s.Nickname,
		AvatarID:   s.AvatarID,
		EmoteID:    id,
		Label:      lbl,
		SentAtUnix: time.Now().Unix(),
	})
}

func (a *CityActor) handleSetMemberRole(s *Session, req domain.SetMemberRolePayload) {
	if a.ownerID != "system" && a.ownerID != s.PlayerID {
		a.sendError(s, "FORBIDDEN_OWNER_ONLY", "仅主城主可调整协理权限")
		return
	}
	target := strings.TrimSpace(req.TargetPlayerID)
	if target == "" || target == a.ownerID {
		return
	}
	role := strings.ToLower(strings.TrimSpace(req.Role))
	if role != "builder" && role != "visitor" {
		a.sendError(s, "INVALID_ROLE", "role must be builder or visitor")
		return
	}
	m, ok := a.members[target]
	if !ok {
		m = domain.CityMember{PlayerID: target, Nickname: target, AvatarID: "avatar_01"}
	}
	m.Role = role
	a.members[target] = m
	a.dirty = true
	a.persistIfDirty()
	a.broadcastRoster()
}

func (a *CityActor) handleSetOpenBuild(s *Session, req domain.SetOpenBuildPayload) {
	if a.ownerID != "system" && a.ownerID != s.PlayerID {
		a.sendError(s, "FORBIDDEN_OWNER_ONLY", "仅主城主可切换开放共建开关")
		return
	}
	a.openBuild = req.OpenBuild
	a.dirty = true
	a.persistIfDirty()
	a.broadcastRoster()
}

func (a *CityActor) handleUpdateAvatar(s *Session, avatarID string) {
	av := strings.TrimSpace(avatarID)
	switch av {
	case "avatar_01", "avatar_02", "avatar_03", "avatar_04",
		"avatar_05", "avatar_06", "avatar_07", "avatar_08":
	default:
		return
	}
	s.AvatarID = av
	if m, ok := a.members[s.PlayerID]; ok {
		m.AvatarID = av
		a.members[s.PlayerID] = m
	}
	a.dirty = true
	a.broadcastRoster()
}

func (a *CityActor) handleCursorMove(s *Session, x, y int) {
	if x < 0 || y < 0 || x >= a.width || y >= a.height {
		return
	}
	s.CursorX = x
	s.CursorY = y
	a.broadcast("cursor_moved", domain.CursorMovePayload{
		PlayerID: s.PlayerID,
		Nickname: s.Nickname,
		AvatarID: s.AvatarID,
		X:        x,
		Y:        y,
	})
}

func (a *CityActor) handleAdjustTreasury(m msgAdjustTreasury) treasuryResult {
	after := a.stats.Treasury + m.delta
	if m.delta < 0 && after < m.minAfter {
		return treasuryResult{ok: false, errMsg: "国库银两不足", newBalance: a.stats.Treasury, newHonor: a.honor}
	}
	a.stats.Treasury = after
	if m.honorAdd != 0 {
		a.honor += m.honorAdd
		if a.honor < 0 {
			a.honor = 0
		}
	}
	a.dirty = true
	a.persistIfDirty()
	if m.newsTitle != "" {
		illus := m.newsIllus
		if illus == "" {
			illus = "illustration-worldnews"
		}
		a.publishNews(m.newsTitle, m.newsBody, illus)
	}
	a.broadcast("city_tick", a.stats)
	return treasuryResult{ok: true, newBalance: a.stats.Treasury, newHonor: a.honor}
}

func (a *CityActor) handleNeighborAid(m msgNeighborAid) neighborAidResult {
	extinguished := len(a.disasters)
	if extinguished > 0 {
		a.disasters = make(map[string]domain.DisasterInstance)
		a.broadcast("disasters_updated", domain.DisastersUpdatedPayload{Disasters: a.listDisasters()})
	}
	if m.silverGift > 0 {
		a.stats.Treasury += m.silverGift
	}
	a.dirty = true
	a.persistIfDirty()
	a.publishNews(
		"邻城千里驰援",
		fmt.Sprintf("邻城【%s】城主 %s 派遣援军驰援，扑灭 %d 处灾情并援助银两 %d 两！", m.fromCityName, m.helperName, extinguished, m.silverGift),
		"illustration-recovery",
	)
	a.broadcast("city_tick", a.stats)
	return neighborAidResult{extinguished: extinguished}
}

func (a *CityActor) handleNeighborCharm(m msgNeighborCharm) neighborCharmResult {
	a.charmCount++
	const bonus int64 = 300
	a.stats.Treasury += bonus
	a.honor += 10
	greeting := strings.TrimSpace(m.greeting)
	if greeting == "" {
		greeting = "招财进宝，仙城兴旺！"
	}
	a.publishNews(
		"邻城串门贴招财符",
		fmt.Sprintf("邻城【%s】城主 %s 串门留符祝福：「%s」，本城国库添喜 %d 两、福禄符 +%d！", m.fromCityName, m.visitorName, greeting, bonus, a.charmCount),
		"illustration-worldnews",
	)
	a.dirty = true
	a.persistIfDirty()
	a.broadcast("city_tick", a.stats)
	return neighborCharmResult{charmCount: a.charmCount, silverBonus: bonus}
}

func (a *CityActor) handleDefenseSettle(req domain.DefenseSettleRequest) domain.DefenseSettleResponse {
	if req.MatchID == "" {
		return domain.DefenseSettleResponse{Ok: false, Error: "missing matchId"}
	}
	if a.settledMatches[req.MatchID] {
		return domain.DefenseSettleResponse{
			Ok:         true,
			Duplicate:  true,
			NewHonor:   a.honor,
			NewBalance: a.stats.Treasury,
		}
	}
	a.settledMatches[req.MatchID] = true
	if req.RewardSilver > 0 {
		a.stats.Treasury += req.RewardSilver
	}
	if req.RewardHonor > 0 {
		a.honor += req.RewardHonor
	}
	unlockedMsg := ""
	if req.Victory {
		a.hasDefenseVictory = true
		for _, lm := range []struct{ id, label string }{
			{"xbld-f5", "藏书阁奇观图纸"},
			{"xbld-f8", "仙舟渡奇观图纸"},
			{"xbld-f3", "招财聚宝城主府图纸"},
		} {
			if !a.unlockedLandmarks[lm.id] {
				a.unlockedLandmarks[lm.id] = true
				unlockedMsg = " 解锁城建地标：" + lm.label + "！"
				break
			}
		}
	}
	headline := req.Headline
	if headline == "" {
		if req.Victory {
			headline = "护城大阵大捷"
		} else {
			headline = "城防演武战报"
		}
	}
	illus := "illustration-recovery"
	if !req.Victory {
		illus = "illustration-404"
	}
	a.publishNews(
		headline,
		fmt.Sprintf("战局（%s）结束，击退 %d 波攻势，国库获赏 %d 两，城池荣誉 +%d。%s", req.Mode, req.WavesCleared, req.RewardSilver, req.RewardHonor, unlockedMsg),
		illus,
	)
	a.evaluateMilestones(true)
	a.dirty = true
	a.persistIfDirty()
	a.broadcast("city_tick", a.stats)
	return domain.DefenseSettleResponse{
		Ok:         true,
		NewHonor:   a.honor,
		NewBalance: a.stats.Treasury,
	}
}

func (a *CityActor) handleTick(forced bool) {
	if !forced && len(a.sessions) == 0 {
		a.persistIfDirty()
		return
	}
	a.stats.ServerTick++
	a.stats.GameMonth++
	if a.stats.GameMonth > 12 {
		a.stats.GameMonth = 1
		a.stats.GameYear++
	}

	// 1. 推进活跃灾害（旋风移动 / 倒计时自然消退）
	if len(a.disasters) > 0 {
		for id, d := range a.disasters {
			d.TTLTicks--
			if d.TTLTicks <= 0 {
				delete(a.disasters, id)
				continue
			}
			if d.Kind == "tornado" {
				d.X = clampInt(d.X+int((a.stats.ServerTick%3)-1), 0, a.width-1)
				d.Y = clampInt(d.Y+int(((a.stats.ServerTick/2)%3)-1), 0, a.height-1)
			}
			a.disasters[id] = d
		}
		a.broadcast("disasters_updated", domain.DisastersUpdatedPayload{Disasters: a.listDisasters()})
	}

	// 2. 分区 RCI 自动成长：按确定性坐标遍历，每个 Tick 最多自然生长 2 栋满足（正需求 + 有路可达 + 供电达标）的规划格
	a.recomputeUtilitiesAndStats()
	wateredSet := make(map[[2]int]bool, len(a.stats.WateredCoords))
	for _, wc := range a.stats.WateredCoords {
		wateredSet[[2]int{wc.X, wc.Y}] = true
	}
	zoneCoords := make([][2]int, 0, len(a.zones))
	for coord := range a.zones {
		zoneCoords = append(zoneCoords, coord)
	}
	sort.Slice(zoneCoords, func(i, j int) bool {
		if zoneCoords[i][1] != zoneCoords[j][1] {
			return zoneCoords[i][1] < zoneCoords[j][1]
		}
		return zoneCoords[i][0] < zoneCoords[j][0]
	})
	grown := 0
	for _, coord := range zoneCoords {
		z := a.zones[coord]
		if grown >= 2 {
			break
		}
		if a.occupancy[coord] != "" || a.isWaterTile(coord[0], coord[1]) {
			continue
		}
		if !sim.HasNearbyRoad(coord[0], coord[1], a.width, a.height, a.occupancy, a.buildings) {
			continue
		}
		watered := wateredSet[coord]
		assetID, role := sim.PickGrowthAssetForZone(z.ZoneID, watered, a.stats.ServerTick, coord[0], coord[1])
		if assetID == "" {
			continue
		}
		if (role == "R" && a.stats.RciR <= 0) || (role == "C" && a.stats.RciC <= 0) || (role == "I" && a.stats.RciI <= 0) {
			continue
		}
		if a.stats.PowerProduced < a.stats.PowerDemand {
			continue
		}
		a.seq++
		inst := domain.BuildingInstance{
			InstanceID:  fmt.Sprintf("grow_%s_%d_%d", a.cityID, a.stats.ServerTick, a.seq),
			AssetID:     assetID,
			X:           coord[0],
			Y:           coord[1],
			W:           1,
			H:           1,
			OwnerID:     "zone_growth",
			OwnerName:   "自然兴建",
			BuiltAtUnix: time.Now().Unix(),
		}
		a.registerBuilding(inst)
		a.recomputeUtilitiesAndStats()
		inst = a.buildings[inst.InstanceID]
		a.broadcast("building_placed", inst)
		grown++
	}

	// 3. 财政结算：按 R/C/I 税率收税，叠加「烟火旺街」邻接彩蛋轻奖励，按拨款比例计提维护与债券利息，并设防死锁救济下限
	prosperous := sim.ComputeProsperousStreetCount(a.buildings)
	a.stats.ProsperousStreets = prosperous
	var taxIncome int64 = int64(prosperous * 6)
	var upkeep int64
	for _, b := range a.buildings {
		r, ok := domain.LookupBuildingRule(b.AssetID, b.W, b.H)
		if !ok {
			continue
		}
		if r.TaxPerTick > 0 && b.Powered {
			rate := 7
			switch sim.ClassifyBuildingRole(b.AssetID) {
			case "R":
				rate = a.stats.Budget.TaxResidential
			case "C":
				rate = a.stats.Budget.TaxCommercial
			case "I":
				rate = a.stats.Budget.TaxIndustrial
			}
			mult := int64(rate)
			if b.Watered {
				mult += 2 // 供水覆盖带来地价与税收加成
			}
			taxIncome += (r.TaxPerTick * mult) / 7
		}
		if sim.IsRoadAsset(b.AssetID) {
			upkeep += int64(maxInt(1, (3*maxInt(25, a.stats.Budget.FundingTransport)+50)/100))
		} else if r.PowerProduced > 0 || r.WaterProduced > 0 {
			upkeep += int64(maxInt(1, (3*maxInt(25, a.stats.Budget.FundingServices)+50)/100))
		}
	}
	bondInterest := a.stats.Budget.BondDebt / 200
	a.stats.LastTaxIncome = taxIncome
	a.stats.LastUpkeepExpense = upkeep + bondInterest
	a.stats.Treasury += taxIncome - a.stats.LastUpkeepExpense
	if a.stats.Treasury < -5000 {
		a.stats.Treasury = -5000
	}
	a.stats.OnlinePlayers = len(a.sessions)

	// 4. 人口里程碑与「烟火旺街」鲜活彩蛋新闻事件
	if prosperous > 0 && !a.milestoneProsperousStreet {
		a.milestoneProsperousStreet = true
		a.publishNews("烟火旺街初成！", fmt.Sprintf("《%s》出现 %d 户「商居园邻」烟火旺街，商客云集，每轮额外添税银 +%d 两！", a.name, prosperous, prosperous*6), "illustration-worldnews")
	}
	if a.stats.Population >= 500 && !a.milestonePop500 {
		a.milestonePop500 = true
		a.publishNews("云间新镇初成！", fmt.Sprintf("《%s》常住人口突破 500 人，坊市渐兴！", a.name), "illustration-worldnews")
	}
	if a.stats.Population >= 1000 && !a.milestonePop1000 {
		a.milestonePop1000 = true
		a.publishNews("千人仙城庆典", fmt.Sprintf("《%s》人口突破 1,000 人大关，跻身九州名城之列！", a.name), "illustration-401")
	}
	a.evaluateMilestones(true)

	a.dirty = true
	if forced || a.stats.ServerTick%5 == 0 {
		a.persistIfDirty()
	}
	a.broadcast("city_tick", a.stats)
}

func (a *CityActor) retileNetworkAround(centerID string, matchFn func(string) bool, resolveFn func(int) string) (domain.BuildingInstance, []domain.BuildingInstance) {
	center := a.buildings[centerID]
	center.AssetID = a.computeNetworkAssetAt(center.X, center.Y, matchFn, resolveFn)
	a.buildings[centerID] = center
	neighbors := a.retileNeighborsOnly(center.X, center.Y, matchFn, resolveFn)
	return center, neighbors
}

func (a *CityActor) retileNeighborsOnly(cx, cy int, matchFn func(string) bool, resolveFn func(int) string) []domain.BuildingInstance {
	var updated []domain.BuildingInstance
	for _, nb := range sim.Neighbors4(cx, cy) {
		occ := a.occupancy[nb]
		if occ == "" {
			continue
		}
		b, ok := a.buildings[occ]
		if !ok || !matchFn(b.AssetID) {
			continue
		}
		newID := a.computeNetworkAssetAt(b.X, b.Y, matchFn, resolveFn)
		if newID != b.AssetID {
			b.AssetID = newID
			a.buildings[occ] = b
			updated = append(updated, b)
		}
	}
	return updated
}

func (a *CityActor) computeNetworkAssetAt(x, y int, matchFn func(string) bool, resolveFn func(int) string) string {
	mask := 0
	nbs := sim.Neighbors4(x, y)
	bits := [4]int{sim.BitL, sim.BitR, sim.BitT, sim.BitB}
	for i, nb := range nbs {
		if occ := a.occupancy[nb]; occ != "" {
			if b, ok := a.buildings[occ]; ok && matchFn(b.AssetID) {
				mask |= bits[i]
			}
		}
	}
	return resolveFn(mask)
}

func (a *CityActor) retilePipesAround(cx, cy int) []domain.UndergroundCell {
	targets := [][2]int{{cx, cy}}
	for _, nb := range sim.Neighbors4(cx, cy) {
		targets = append(targets, nb)
	}
	var updated []domain.UndergroundCell
	bits := [4]int{sim.BitL, sim.BitR, sim.BitT, sim.BitB}
	for _, pt := range targets {
		cell, ok := a.underground[pt]
		if !ok {
			continue
		}
		mask := 0
		for i, nb := range sim.Neighbors4(pt[0], pt[1]) {
			if _, has := a.underground[nb]; has {
				mask |= bits[i]
			}
		}
		cell.AssetID = sim.ResolvePipeAsset(mask)
		a.underground[pt] = cell
		updated = append(updated, cell)
	}
	return updated
}

func (a *CityActor) recomputeAllAutoTiles() {
	for id, b := range a.buildings {
		if sim.IsRoadAsset(b.AssetID) {
			b.AssetID = a.computeNetworkAssetAt(b.X, b.Y, sim.IsRoadAsset, sim.ResolveRoadAsset)
			a.buildings[id] = b
		} else if sim.IsPowerLineAsset(b.AssetID) {
			b.AssetID = a.computeNetworkAssetAt(b.X, b.Y, sim.IsPowerLineAsset, sim.ResolvePowerLineAsset)
			a.buildings[id] = b
		}
	}
	bits := [4]int{sim.BitL, sim.BitR, sim.BitT, sim.BitB}
	for pt, cell := range a.underground {
		mask := 0
		for i, nb := range sim.Neighbors4(pt[0], pt[1]) {
			if _, has := a.underground[nb]; has {
				mask |= bits[i]
			}
		}
		cell.AssetID = sim.ResolvePipeAsset(mask)
		a.underground[pt] = cell
	}
}

func (a *CityActor) recomputeUtilitiesAndStats() {
	util := sim.ComputeUtilities(a.width, a.height, a.terrain, a.buildings, a.occupancy, a.underground)
	var pop int
	for _, b := range a.buildings {
		if r, ok := domain.LookupBuildingRule(b.AssetID, b.W, b.H); ok {
			if b.Powered {
				pop += r.PopCapacity
			} else {
				pop += r.PopCapacity / 4
			}
		}
	}
	rciR, rciC, rciI := sim.ComputeRCIDemand(a.buildings, a.stats.Budget, util.PowerProduced, util.PowerDemand)

	a.stats.Population = pop
	a.stats.PowerProduced = util.PowerProduced
	a.stats.PowerDemand = util.PowerDemand
	a.stats.WaterProduced = util.WaterProduced
	a.stats.WaterDemand = util.WaterDemand
	a.stats.RciR = rciR
	a.stats.RciC = rciC
	a.stats.RciI = rciI
	a.stats.UnpoweredCount = len(util.UnpoweredCoords)
	a.stats.WateredTileCount = len(util.WateredCoords)
	a.stats.UnpoweredCoords = util.UnpoweredCoords
	a.stats.WateredCoords = util.WateredCoords
	a.stats.OnlinePlayers = len(a.sessions)
}

func (a *CityActor) isWaterTile(x, y int) bool {
	if t, ok := a.terrain[[2]int{x, y}]; ok {
		return t.TerrainID == "xter-10" || strings.HasPrefix(t.TerrainID, "xter-3")
	}
	return false
}

func (a *CityActor) publishNews(headline, body, illustrationID string) {
	a.seq++
	ev := domain.NewsEvent{
		NewsID:         fmt.Sprintf("news_%d_%d", time.Now().UnixMilli(), a.seq),
		Headline:       headline,
		Body:           body,
		IllustrationID: illustrationID,
		CreatedAtUnix:  time.Now().Unix(),
	}
	a.recentNews = append(a.recentNews, ev)
	if len(a.recentNews) > 10 {
		a.recentNews = a.recentNews[len(a.recentNews)-10:]
	}
	a.broadcast("news_event", ev)
}

func (a *CityActor) canPlace(gx, gy, w, h int) bool {
	for dx := 0; dx < w; dx++ {
		for dy := 0; dy < h; dy++ {
			x, y := gx+dx, gy+dy
			if x < 0 || y < 0 || x >= a.width || y >= a.height {
				return false
			}
			if a.isWaterTile(x, y) {
				return false
			}
			if occ := a.occupancy[[2]int{x, y}]; occ != "" {
				return false
			}
		}
	}
	return true
}

func (a *CityActor) registerBuilding(b domain.BuildingInstance) {
	a.buildings[b.InstanceID] = b
	for dx := 0; dx < maxInt(1, b.W); dx++ {
		for dy := 0; dy < maxInt(1, b.H); dy++ {
			a.occupancy[[2]int{b.X + dx, b.Y + dy}] = b.InstanceID
		}
	}
}

func (a *CityActor) listDisasters() []domain.DisasterInstance {
	out := make([]domain.DisasterInstance, 0, len(a.disasters))
	for _, d := range a.disasters {
		out = append(out, d)
	}
	return out
}

func computeProsperityTier(pop, buildings, honor int) int {
	score := pop + buildings*12 + honor*5
	switch {
	case score >= 1400:
		return 4
	case score >= 700:
		return 3
	case score >= 280:
		return 2
	default:
		return 1
	}
}

func worldMapSlot(idx int) (float64, float64) {
	slots := [][2]float64{
		{0.50, 0.52}, {0.26, 0.64}, {0.74, 0.62}, {0.34, 0.34},
		{0.68, 0.35}, {0.18, 0.42}, {0.82, 0.44}, {0.48, 0.76},
		{0.52, 0.24}, {0.22, 0.78}, {0.78, 0.76}, {0.20, 0.22},
		{0.80, 0.22}, {0.38, 0.60}, {0.62, 0.58}, {0.42, 0.44},
	}
	s := slots[idx%len(slots)]
	return s[0], s[1]
}

// computeDefenseSynergy 将真实城建布局转化为守城可视化战术词条（电厂->雷塔攻速、水厂->寒水减速、消防/医馆->抢修回血、市政地标->开局灵力与城防）
func (a *CityActor) computeDefenseSynergy() domain.CityDefenseSynergy {
	powerPlants := 0
	waterPlants := 0
	emergencyCivic := 0
	landmarks := 0
	for _, b := range a.buildings {
		id := strings.ToLower(b.AssetID)
		switch id {
		case "xbld-c8", "xbld-c9":
			powerPlants++
		case "xbld-dc", "xbld-eb":
			waterPlants++
		case "xbld-d3", "xbld-d1":
			emergencyCivic++
		case "xbld-d0", "xbld-f3", "xbld-f5", "xbld-f8", "xbld-d6":
			landmarks++
		}
	}
	pCov := 60
	if a.stats.PowerDemand > 0 {
		pCov = clampInt(a.stats.PowerProduced*100/a.stats.PowerDemand, 0, 100)
	}
	wCov := clampInt(a.stats.WateredTileCount*3, 0, 100)
	thunderHaste := clampInt(powerPlants*8+pCov/10, 0, 25)
	waterSlow := clampInt(waterPlants*8+wCov/10, 0, 25)
	repairBoost := clampInt(emergencyCivic*15, 0, 35)
	spiritBonus := clampInt(landmarks*12+len(a.unlockedLandmarks)*8, 0, 60)
	hpBonus := clampInt((pCov+wCov)/3+landmarks*15, 0, 120)

	tags := make([]string, 0, 4)
	if thunderHaste > 0 {
		tags = append(tags, fmt.Sprintf("灵电充沛：雷塔攻速+%d%%", thunderHaste))
	}
	if waterSlow > 0 {
		tags = append(tags, fmt.Sprintf("水脉通达：寒水缓速+%d%%", waterSlow))
	}
	if repairBoost > 0 {
		tags = append(tags, fmt.Sprintf("应急齐备：抢修回血+%d%%", repairBoost))
	}
	if spiritBonus > 0 {
		tags = append(tags, fmt.Sprintf("地标聚灵：开局灵力+%d", spiritBonus))
	}
	roadPath := sim.ExtractDefenseRoadPath(a.buildings, a.width, a.height)
	landmarkNodes := sim.ExtractDefenseLandmarks(a.buildings)
	if len(landmarkNodes) > 0 {
		tags = append(tags, fmt.Sprintf("实体阵眼：%d 处直连战场", len(landmarkNodes)))
	}
	return domain.CityDefenseSynergy{
		PowerCoveragePct: pCov,
		WaterCoveragePct: wCov,
		ThunderHastePct:  thunderHaste,
		WaterSlowPct:     waterSlow,
		RepairBoostPct:   repairBoost,
		StartSpiritBonus: spiritBonus,
		MaxHpBonus:       hpBonus,
		SummaryTags:      tags,
		RoadPath:         roadPath,
		LandmarkNodes:    landmarkNodes,
	}
}

func (a *CityActor) buildMilestones() []domain.CityMilestone {
	hasCivic := false
	for _, b := range a.buildings {
		id := strings.ToLower(b.AssetID)
		if id == "xbld-d0" || id == "xbld-f3" || id == "xbld-f5" || id == "xbld-f8" || id == "xbld-d3" {
			hasCivic = true
			break
		}
	}
	defs := []struct {
		id     string
		title  string
		desc   string
		done   bool
		silver int64
		honor  int
	}{
		{"ms_power_water", "初通水电", "城池同时具备供电产出与地下供水覆盖（一次性里程碑，无每日任务）", a.stats.PowerProduced > 0 && a.stats.WateredTileCount > 0, 800, 20},
		{"ms_pop_150", "百户云集", "通过规划住宅与配套使城池人口达到 150 人", a.stats.Population >= 150, 1200, 30},
		{"ms_landmark", "立城公署", "城内建成府衙、城主府、消防署或奇观地标", hasCivic, 1000, 25},
		{"ms_trade_or_aid", "四海睦邻", "完成任意一次跨城商贸、邻城驰援或串门贴招财符", a.hasSocialAction || a.charmCount > 0, 1500, 40},
		{"ms_first_defense", "护城初捷", "参与一次协同守城或城主攻防演武并取得胜利", a.hasDefenseVictory, 2000, 60},
		{"ms_prosperity_3", "三阶仙城", "城池大区繁荣度晋升至 Lv.3 以上", computeProsperityTier(a.stats.Population, len(a.buildings), a.honor) >= 3, 2500, 80},
	}
	out := make([]domain.CityMilestone, 0, len(defs))
	for _, d := range defs {
		completed := a.completedMilestones[d.id] || d.done
		out = append(out, domain.CityMilestone{
			MilestoneID:  d.id,
			Title:        d.title,
			Description:  d.desc,
			Completed:    completed,
			RewardSilver: d.silver,
			RewardHonor:  d.honor,
		})
	}
	return out
}

func (a *CityActor) evaluateMilestones(emitNews bool) {
	for _, ms := range a.buildMilestones() {
		if ms.Completed && !a.completedMilestones[ms.MilestoneID] {
			a.completedMilestones[ms.MilestoneID] = true
			if emitNews {
				a.stats.Treasury += ms.RewardSilver
				a.honor += ms.RewardHonor
				a.publishNews(
					"城主里程碑达成："+ms.Title,
					fmt.Sprintf("本城达成一次性晋升目标【%s】，国库奖赏 %d 两，荣誉 +%d！（随时游玩随时领，绝无每日打卡）", ms.Title, ms.RewardSilver, ms.RewardHonor),
					"illustration-planning",
				)
			}
		}
	}
}

func (a *CityActor) buildSummary() domain.CitySummary {
	return domain.CitySummary{
		CityID:         a.cityID,
		Name:           a.name,
		OwnerID:        a.ownerID,
		OwnerName:      a.ownerName,
		Width:          a.width,
		Height:         a.height,
		Population:     a.stats.Population,
		Treasury:       a.stats.Treasury,
		OnlinePlayers:  len(a.sessions),
		BuildingCount:  len(a.buildings),
		MapX:           a.mapX,
		MapY:           a.mapY,
		ProsperityTier: computeProsperityTier(a.stats.Population, len(a.buildings), a.honor),
		Honor:          a.honor,
		HasDisaster:    len(a.disasters) > 0,
		OpenBuild:      a.openBuild,
		CharmCount:     a.charmCount,
		SharedThemeID:  a.sharedThemeID,
	}
}

func (a *CityActor) buildSnapshot() domain.CitySnapshot {
	terrains := make([]domain.TileCell, 0, len(a.terrain))
	for _, t := range a.terrain {
		terrains = append(terrains, t)
	}
	zones := make([]domain.ZoneCell, 0, len(a.zones))
	for _, z := range a.zones {
		zones = append(zones, z)
	}
	under := make([]domain.UndergroundCell, 0, len(a.underground))
	for _, u := range a.underground {
		under = append(under, u)
	}
	blds := make([]domain.BuildingInstance, 0, len(a.buildings))
	for _, b := range a.buildings {
		blds = append(blds, b)
	}
	settled := make([]string, 0, len(a.settledMatches))
	for mid := range a.settledMatches {
		settled = append(settled, mid)
	}
	landmarks := make([]string, 0, len(a.unlockedLandmarks))
	for lm := range a.unlockedLandmarks {
		landmarks = append(landmarks, lm)
	}
	compMs := make([]string, 0, len(a.completedMilestones))
	for id := range a.completedMilestones {
		compMs = append(compMs, id)
	}
	return domain.CitySnapshot{
		CityID:              a.cityID,
		Name:                a.name,
		OwnerID:             a.ownerID,
		OwnerName:           a.ownerName,
		Width:               a.width,
		Height:              a.height,
		Stats:               a.stats,
		TerrainOverrides:    terrains,
		Zones:               zones,
		Underground:         under,
		Buildings:           blds,
		Disasters:           a.listDisasters(),
		RecentNews:          append([]domain.NewsEvent(nil), a.recentNews...),
		OpenBuild:           a.openBuild,
		Members:             a.buildMembersList(),
		OnlineRoster:        a.buildOnlineRoster(),
		Honor:               a.honor,
		MapX:                a.mapX,
		MapY:                a.mapY,
		SettledMatches:      settled,
		CharmCount:          a.charmCount,
		SharedThemeID:       a.sharedThemeID,
		UnlockedLandmarks:   landmarks,
		CompletedMilestones: compMs,
		HasSocialAction:     a.hasSocialAction,
		HasDefenseVictory:   a.hasDefenseVictory,
		DefenseSynergy:      a.computeDefenseSynergy(),
		Milestones:          a.buildMilestones(),
	}
}

func (a *CityActor) persistIfDirty() {
	if !a.dirty || a.store == nil {
		return
	}
	if err := a.store.Save(a.buildSnapshot()); err != nil {
		log.Printf("city_actor city_id=%s event=persist_failed err=%v", a.cityID, err)
		return
	}
	a.dirty = false
}

func (a *CityActor) sendError(s *Session, code, msg string) {
	a.sendTo(s, "error", domain.ErrorPayload{Code: code, Message: msg})
}

func (a *CityActor) sendTo(s *Session, msgType string, payload any) {
	frame, err := encodeEnvelope(msgType, a.seq, a.cityID, payload)
	if err != nil {
		return
	}
	select {
	case s.Outbound <- frame:
	default:
		log.Printf("city_actor city_id=%s event=slow_client_drop session_id=%s", a.cityID, s.SessionID)
	}
}

func (a *CityActor) broadcast(msgType string, payload any) {
	frame, err := encodeEnvelope(msgType, a.seq, a.cityID, payload)
	if err != nil {
		return
	}
	for _, s := range a.sessions {
		select {
		case s.Outbound <- frame:
		default:
			log.Printf("city_actor city_id=%s event=slow_client_drop session_id=%s", a.cityID, s.SessionID)
		}
	}
}

func encodeEnvelope(msgType string, seq int64, cityID string, payload any) (string, error) {
	p, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	env := domain.WsEnvelope{
		Type:        msgType,
		Seq:         seq,
		CityID:      cityID,
		PayloadJSON: string(p),
	}
	raw, err := json.Marshal(env)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// CityHub 管理本节点内所有活跃城池 Actor、大区协调 Actor 与良心外观/游历 ProfileActor（独立于上游回合制战斗节点）
type CityHub struct {
	mu           sync.RWMutex
	actors       map[string]*CityActor
	region       *RegionWorldActor
	profiles     *ProfileActor
	workshop     *WorkshopActor
	store        store.CityStore
	tickInterval time.Duration
	seq          int64
}

func NewCityHub(st store.CityStore, tickInterval time.Duration) (*CityHub, error) {
	h := &CityHub{
		actors:       make(map[string]*CityActor),
		store:        st,
		tickInterval: tickInterval,
	}
	if st != nil {
		snaps, err := st.LoadAll()
		if err != nil {
			return nil, err
		}
		for _, snap := range snaps {
			h.actors[snap.CityID] = NewCityActor(snap, st, tickInterval)
		}
	}
	if len(h.actors) == 0 {
		h.seedDefaultCity()
	}
	profilePath := ""
	workshopPath := ""
	if fs, ok := st.(*store.FileStore); ok && fs.Dir() != "" {
		profilePath = filepath.Join(fs.Dir(), "profiles", "profiles.json")
		workshopPath = filepath.Join(fs.Dir(), "workshop", "puzzles.json")
	}
	h.profiles = NewProfileActor(profilePath)
	h.region = NewRegionWorldActor(h)
	h.workshop = NewWorkshopActor(h, workshopPath)
	return h, nil
}

func (h *CityHub) Region() *RegionWorldActor {
	return h.region
}

func (h *CityHub) Profiles() *ProfileActor {
	return h.profiles
}

func (h *CityHub) Workshop() *WorkshopActor {
	return h.workshop
}

func (h *CityHub) CountCitiesByOwner(ownerID string) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	cnt := 0
	for _, a := range h.actors {
		if a.Summary().OwnerID == ownerID {
			cnt++
		}
	}
	return cnt
}

func (h *CityHub) seedDefaultCity() {
	snap := buildStarterCitySnapshot("yunjian-main", "云岫仙城（公共联机城池）", "system", "云间仙府", 24, 24)
	a := NewCityActor(snap, h.store, h.tickInterval)
	h.actors[snap.CityID] = a
	if h.store != nil {
		_ = h.store.Save(a.Snapshot())
	}
}

func (h *CityHub) ListSummaries() []domain.CitySummary {
	h.mu.RLock()
	actors := make([]*CityActor, 0, len(h.actors))
	for _, a := range h.actors {
		actors = append(actors, a)
	}
	h.mu.RUnlock()

	out := make([]domain.CitySummary, 0, len(actors))
	for _, a := range actors {
		out = append(out, a.Summary())
	}
	return out
}

func (h *CityHub) Get(cityID string) (*CityActor, bool) {
	h.mu.RLock()
	a, ok := h.actors[cityID]
	h.mu.RUnlock()
	return a, ok
}

func (h *CityHub) CreateCity(name, ownerID, ownerName string, width, height int) domain.CitySummary {
	h.mu.Lock()
	h.seq++
	cid := fmt.Sprintf("city_%d_%d", time.Now().Unix(), h.seq)
	if width < 12 || width > 64 {
		width = 24
	}
	if height < 12 || height > 64 {
		height = 24
	}
	snap := buildStarterCitySnapshot(cid, name, ownerID, ownerName, width, height)
	mx, my := worldMapSlot(len(h.actors))
	snap.MapX = mx
	snap.MapY = my
	a := NewCityActor(snap, h.store, h.tickInterval)
	h.actors[cid] = a
	h.mu.Unlock()

	if h.store != nil {
		_ = h.store.Save(a.Snapshot())
	}
	return a.Summary()
}

func (h *CityHub) Shutdown() {
	if h.workshop != nil {
		h.workshop.Stop()
	}
	if h.region != nil {
		h.region.Stop()
	}
	if h.profiles != nil {
		h.profiles.Stop()
	}
	h.mu.RLock()
	actors := make([]*CityActor, 0, len(h.actors))
	for _, a := range h.actors {
		actors = append(actors, a)
	}
	h.mu.RUnlock()
	for _, a := range actors {
		a.Stop()
	}
}

func buildStarterCitySnapshot(cityID, name, ownerID, ownerName string, width, height int) domain.CitySnapshot {
	snap := domain.CitySnapshot{
		CityID:    cityID,
		Name:      name,
		OwnerID:   ownerID,
		OwnerName: ownerName,
		Width:     width,
		Height:    height,
		Stats: domain.CityStats{
			Treasury:  50000,
			GameYear:  1950,
			GameMonth: 1,
			Budget: domain.BudgetPolicy{
				TaxResidential:   7,
				TaxCommercial:    7,
				TaxIndustrial:    7,
				FundingServices:  100,
				FundingTransport: 100,
			},
		},
	}
	riverY := height - 4
	for x := 0; x < width; x++ {
		snap.TerrainOverrides = append(snap.TerrainOverrides,
			domain.TileCell{X: x, Y: riverY, TerrainID: "xter-10", Elevation: 0},
			domain.TileCell{X: x, Y: riverY + 1, TerrainID: "xter-10", Elevation: 0},
		)
	}

	// 初始规划几块待发育住宅/商业分区（便于演示 RCI 自然成长）
	snap.Zones = []domain.ZoneCell{
		{X: 8, Y: 11, ZoneID: "zone-residential-light"},
		{X: 12, Y: 11, ZoneID: "zone-commercial-light"},
		{X: 13, Y: 11, ZoneID: "zone-industrial-light"},
	}

	// 初始地下供水主干管网（从引水坊向主城延伸）
	for y := 9; y <= riverY-1; y++ {
		snap.Underground = append(snap.Underground, domain.UndergroundCell{X: 14, Y: y, AssetID: "xund-11"})
	}
	for x := 7; x <= 14; x++ {
		snap.Underground = append(snap.Underground, domain.UndergroundCell{X: x, Y: 9, AssetID: "xund-10"})
	}

	now := time.Now().Unix()
	seq := 1
	add := func(assetID string, x, y, w, h int) {
		snap.Buildings = append(snap.Buildings, domain.BuildingInstance{
			InstanceID:  fmt.Sprintf("seed_%s_%d", cityID, seq),
			AssetID:     assetID,
			X:           x,
			Y:           y,
			W:           w,
			H:           h,
			OwnerID:     ownerID,
			OwnerName:   ownerName,
			BuiltAtUnix: now,
		})
		seq++
	}
	// 主干十字大道（将自动拼接出十字路口）
	for x := 5; x <= 16; x++ {
		add("xbld-1d", x, 10, 1, 1)
	}
	for y := 9; y <= 13; y++ {
		if y != 10 {
			add("xbld-1e", 10, y, 1, 1)
		}
	}
	add("xbld-d0", 9, 6, 3, 3)       // 3x3 府衙
	add("xbld-f3", 6, 7, 2, 2)       // 2x2 城主府
	add("xbld-c8", 14, 7, 1, 1)      // 灵风电厂
	add("xbld-0e", 13, 7, 1, 1)      // 输电线连通电厂 -> 府衙
	add("xbld-0e", 12, 7, 1, 1)      // 输电线连通府衙
	add("xbld-0e", 8, 7, 1, 1)       // 输电线连通府衙 -> 城主府
	add("xbld-70", 6, 11, 1, 1)      // 住宅（未拉电线跨路，进入即可直观看到断电标记，拉电线即通电！）
	add("xbld-71", 7, 11, 1, 1)
	add("xbld-7c", 11, 11, 1, 1)     // 商肆
	add("xbld-dc", 14, riverY-1, 1, 1) // 引水坊
	add("xbld-0d", 9, 11, 1, 1)      // 游园
	add("xbld-06", 4, 6, 1, 1)       // 青松
	return snap
}
