package actor

import (
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"city_node/internal/domain"
	"city_node/internal/store"
)

// Session 表示单个已认证玩家在城池 Actor 中的推送通道（Actor 仅向其只写非阻塞出站队列）
type Session struct {
	SessionID string
	PlayerID  string
	Nickname  string
	Outbound  chan string
}

type actorMsg interface {
	isActorMsg()
}

type msgJoin struct {
	session *Session
}

type msgLeave struct {
	sessionID string
}

type msgPlace struct {
	session *Session
	req     domain.PlaceBuildingPayload
}

type msgBulldoze struct {
	session *Session
	req     domain.BulldozePayload
}

type msgChat struct {
	session *Session
	text    string
}

type msgSummary struct {
	reply chan domain.CitySummary
}

type msgSnapshot struct {
	reply chan domain.CitySnapshot
}

type msgStop struct {
	done chan struct{}
}

func (msgJoin) isActorMsg()     {}
func (msgLeave) isActorMsg()    {}
func (msgPlace) isActorMsg()    {}
func (msgBulldoze) isActorMsg() {}
func (msgChat) isActorMsg()     {}
func (msgSummary) isActorMsg()  {}
func (msgSnapshot) isActorMsg() {}
func (msgStop) isActorMsg()     {}

// CityActor 遵循 Actor 模型：每座城池独立协程串行消费消息、状态私有、广播不可变 JSON 帧
type CityActor struct {
	cityID       string
	inbox        chan actorMsg
	stopped      chan struct{}
	stopOnce     sync.Once
	store        store.CityStore
	tickInterval time.Duration

	// 以下字段严格归 Actor 单协程私有，外部禁止直接访问
	name      string
	ownerID   string
	ownerName string
	width     int
	height    int
	stats     domain.CityStats
	terrain   map[[2]int]domain.TileCell
	buildings map[string]domain.BuildingInstance
	occupancy map[[2]int]string
	sessions  map[string]*Session
	seq       int64
	dirty     bool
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
	a := &CityActor{
		cityID:       snap.CityID,
		inbox:        make(chan actorMsg, 256),
		stopped:      make(chan struct{}),
		store:        st,
		tickInterval: tickInterval,
		name:         snap.Name,
		ownerID:      snap.OwnerID,
		ownerName:    snap.OwnerName,
		width:        w,
		height:       h,
		stats:        snap.Stats,
		terrain:      make(map[[2]int]domain.TileCell, len(snap.TerrainOverrides)),
		buildings:    make(map[string]domain.BuildingInstance, len(snap.Buildings)),
		occupancy:    make(map[[2]int]string, len(snap.Buildings)*2),
		sessions:     make(map[string]*Session),
	}
	for _, t := range snap.TerrainOverrides {
		a.terrain[[2]int{t.X, t.Y}] = t
	}
	for _, b := range snap.Buildings {
		a.registerBuilding(b)
	}
	a.recomputeCapacityStats()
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

func (a *CityActor) Join(s *Session) {
	a.send(msgJoin{session: s})
}

func (a *CityActor) Leave(sessionID string) {
	a.send(msgLeave{sessionID: sessionID})
}

func (a *CityActor) PlaceBuilding(s *Session, req domain.PlaceBuildingPayload) {
	a.send(msgPlace{session: s, req: req})
}

func (a *CityActor) Bulldoze(s *Session, req domain.BulldozePayload) {
	a.send(msgBulldoze{session: s, req: req})
}

func (a *CityActor) Chat(s *Session, text string) {
	a.send(msgChat{session: s, text: text})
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
			case msgPlace:
				a.handlePlace(m.session, m.req)
			case msgBulldoze:
				a.handleBulldoze(m.session, m.req)
			case msgChat:
				a.handleChat(m.session, m.text)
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
			a.handleTick()
		}
	}
}

func (a *CityActor) handleJoin(s *Session) {
	a.sessions[s.SessionID] = s
	a.stats.OnlinePlayers = len(a.sessions)

	// 先向新进入的城主下发完整城池快照
	a.sendTo(s, "city_snapshot", a.buildSnapshot())

	// 再向城池内所有在线城主广播成员加入动态
	a.broadcast("player_presence", domain.PresencePayload{
		OnlinePlayers: len(a.sessions),
		PlayerName:    s.Nickname,
		Action:        "joined",
	})
	log.Printf("city_actor city_id=%s event=player_joined player_id=%s online=%d", a.cityID, s.PlayerID, len(a.sessions))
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
		Action:        "left",
	})
	a.persistIfDirty()
	log.Printf("city_actor city_id=%s event=player_left player_id=%s online=%d", a.cityID, s.PlayerID, len(a.sessions))
}

func (a *CityActor) handlePlace(s *Session, req domain.PlaceBuildingPayload) {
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
	a.recomputeCapacityStats()
	a.dirty = true
	a.persistIfDirty()

	a.broadcast("building_placed", inst)
	a.broadcast("city_tick", a.stats)
}

func (a *CityActor) handleBulldoze(s *Session, req domain.BulldozePayload) {
	instID, ok := a.occupancy[[2]int{req.X, req.Y}]
	if !ok || instID == "" {
		a.sendError(s, "EMPTY_TILE", "no building at target tile")
		return
	}
	b, exists := a.buildings[instID]
	if !exists {
		delete(a.occupancy, [2]int{req.X, req.Y})
		return
	}
	for dx := 0; dx < maxInt(1, b.W); dx++ {
		for dy := 0; dy < maxInt(1, b.H); dy++ {
			k := [2]int{b.X + dx, b.Y + dy}
			if a.occupancy[k] == instID {
				delete(a.occupancy, k)
			}
		}
	}
	delete(a.buildings, instID)
	a.recomputeCapacityStats()
	a.dirty = true
	a.persistIfDirty()

	a.broadcast("building_removed", domain.BuildingRemovedPayload{
		InstanceID:   instID,
		X:            req.X,
		Y:            req.Y,
		OperatorName: s.Nickname,
	})
	a.broadcast("city_tick", a.stats)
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
		Text:       text,
		SentAtUnix: time.Now().Unix(),
	})
}

func (a *CityActor) handleTick() {
	if len(a.sessions) == 0 {
		a.persistIfDirty()
		return
	}
	a.stats.ServerTick++
	a.stats.GameMonth++
	if a.stats.GameMonth > 12 {
		a.stats.GameMonth = 1
		a.stats.GameYear++
	}
	var tax int64
	for _, b := range a.buildings {
		if r, ok := domain.LookupBuildingRule(b.AssetID, b.W, b.H); ok {
			tax += r.TaxPerTick
		}
	}
	a.stats.Treasury += tax
	a.stats.OnlinePlayers = len(a.sessions)
	a.dirty = true
	if a.stats.ServerTick%5 == 0 {
		a.persistIfDirty()
	}
	a.broadcast("city_tick", a.stats)
}

func (a *CityActor) canPlace(gx, gy, w, h int) bool {
	for dx := 0; dx < w; dx++ {
		for dy := 0; dy < h; dy++ {
			x, y := gx+dx, gy+dy
			if x < 0 || y < 0 || x >= a.width || y >= a.height {
				return false
			}
			if t, ok := a.terrain[[2]int{x, y}]; ok && (t.TerrainID == "xter-10" || len(t.TerrainID) >= 6 && t.TerrainID[:6] == "xter-3") {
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

func (a *CityActor) recomputeCapacityStats() {
	var pop, pProd, pDem, wProd, wDem int
	for _, b := range a.buildings {
		if r, ok := domain.LookupBuildingRule(b.AssetID, b.W, b.H); ok {
			pop += r.PopCapacity
			pProd += r.PowerProduced
			pDem += r.PowerDemand
			wProd += r.WaterProduced
			wDem += r.WaterDemand
		}
	}
	a.stats.Population = pop
	a.stats.PowerProduced = pProd
	a.stats.PowerDemand = pDem
	a.stats.WaterProduced = wProd
	a.stats.WaterDemand = wDem
	a.stats.OnlinePlayers = len(a.sessions)
}

func (a *CityActor) buildSummary() domain.CitySummary {
	return domain.CitySummary{
		CityID:        a.cityID,
		Name:          a.name,
		OwnerID:       a.ownerID,
		OwnerName:     a.ownerName,
		Width:         a.width,
		Height:        a.height,
		Population:    a.stats.Population,
		Treasury:      a.stats.Treasury,
		OnlinePlayers: len(a.sessions),
		BuildingCount: len(a.buildings),
	}
}

func (a *CityActor) buildSnapshot() domain.CitySnapshot {
	terrains := make([]domain.TileCell, 0, len(a.terrain))
	for _, t := range a.terrain {
		terrains = append(terrains, t)
	}
	blds := make([]domain.BuildingInstance, 0, len(a.buildings))
	for _, b := range a.buildings {
		blds = append(blds, b)
	}
	return domain.CitySnapshot{
		CityID:           a.cityID,
		Name:             a.name,
		OwnerID:          a.ownerID,
		OwnerName:        a.ownerName,
		Width:            a.width,
		Height:           a.height,
		Stats:            a.stats,
		TerrainOverrides: terrains,
		Buildings:        blds,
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

// CityHub 管理本节点内所有活跃城池 Actor（独立于上游回合制战斗节点）
type CityHub struct {
	mu           sync.RWMutex
	actors       map[string]*CityActor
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
	return h, nil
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
	a := NewCityActor(snap, h.store, h.tickInterval)
	h.actors[cid] = a
	h.mu.Unlock()

	if h.store != nil {
		_ = h.store.Save(a.Snapshot())
	}
	return a.Summary()
}

func (h *CityHub) Shutdown() {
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
		},
	}
	// 城池南侧铺设一条景观运河（xter-10 深水格）
	riverY := height - 4
	for x := 0; x < width; x++ {
		snap.TerrainOverrides = append(snap.TerrainOverrides,
			domain.TileCell{X: x, Y: riverY, TerrainID: "xter-10", Elevation: 0},
			domain.TileCell{X: x, Y: riverY + 1, TerrainID: "xter-10", Elevation: 0},
		)
	}
	// 预置初始道家 Q 版城池中心骨架（全部使用真实美术资源包 ID）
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
	for x := 5; x <= 16; x++ {
		add("xbld-1d", x, 10, 1, 1)
	}
	add("xbld-d0", 9, 6, 3, 3)  // 3x3 府衙
	add("xbld-f3", 6, 7, 2, 2)  // 2x2 城主府
	add("xbld-70", 6, 11, 1, 1) // 宅邸
	add("xbld-71", 7, 11, 1, 1)
	add("xbld-7c", 10, 11, 1, 1) // 商肆
	add("xbld-7d", 11, 11, 1, 1) // 客栈
	add("xbld-c8", 14, 7, 1, 1)  // 风电
	add("xbld-dc", 14, riverY-1, 1, 1)
	add("xbld-0d", 9, 11, 1, 1) // 游园
	add("xbld-06", 4, 6, 1, 1)  // 青松
	return snap
}
