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

type workshopMsg interface {
	isWorkshopMsg()
}

type wMsgCastCelebration struct {
	playerID   string
	playerName string
	req        domain.CastCelebrationRequest
	reply      chan domain.CastCelebrationResponse
}
type wMsgClaimCelebration struct {
	playerID   string
	playerName string
	req        domain.ClaimCelebrationRequest
	reply      chan domain.ClaimCelebrationResponse
}
type wMsgListCelebrations struct {
	cityID string
	reply  chan []domain.CityCelebrationEvent
}
type wMsgCreatePuzzle struct {
	playerID   string
	playerName string
	req        domain.CreatePuzzleRequest
	reply      chan domain.CreatePuzzleResponse
}
type wMsgListPuzzles struct {
	viewerID string
	code     string
	reply    chan []domain.CityDefensePuzzle
}
type wMsgRecordPuzzleClear struct {
	puzzleID     string
	playerID     string
	playerName   string
	isVerify     bool
	spiritSpent  int
	done         chan struct{}
}
type wMsgLikePuzzle struct {
	playerID string
	puzzleID string
	reply    chan domain.LikePuzzleResponse
}
type wMsgSetClock struct {
	fn   func() time.Time
	done chan struct{}
}
type wMsgStop struct{ done chan struct{} }

func (wMsgCastCelebration) isWorkshopMsg()   {}
func (wMsgClaimCelebration) isWorkshopMsg()  {}
func (wMsgListCelebrations) isWorkshopMsg()  {}
func (wMsgCreatePuzzle) isWorkshopMsg()      {}
func (wMsgListPuzzles) isWorkshopMsg()       {}
func (wMsgRecordPuzzleClear) isWorkshopMsg() {}
func (wMsgLikePuzzle) isWorkshopMsg()        {}
func (wMsgSetClock) isWorkshopMsg()          {}
func (wMsgStop) isWorkshopMsg()              {}

type celebrationRuntime struct {
	event   domain.CityCelebrationEvent
	claimed map[string]bool
}

type puzzleRecord struct {
	Puzzle    domain.CityDefensePuzzle `json:"puzzle"`
	Clearers  []string                 `json:"clearers,omitempty"`
	Likers    []string                 `json:"likers,omitempty"`
}

// WorkshopActor 单协程串行维护「全城同乐」主城社交气氛事件与「千城演阵坊」UGC 城防考题（严格自证可解 + 防刷）
type WorkshopActor struct {
	hub       *CityHub
	inbox     chan workshopMsg
	stopped   chan struct{}
	stopOnce  sync.Once
	storePath string
	nowFunc   func() time.Time

	seq          int64
	celebrations map[string]*celebrationRuntime
	puzzles      map[string]*puzzleRecord
	codeIndex    map[string]string // shareCode -> puzzleID
}

func NewWorkshopActor(hub *CityHub, storePath string) *WorkshopActor {
	w := &WorkshopActor{
		hub:          hub,
		inbox:        make(chan workshopMsg, 128),
		stopped:      make(chan struct{}),
		storePath:    strings.TrimSpace(storePath),
		nowFunc:      time.Now,
		celebrations: make(map[string]*celebrationRuntime),
		puzzles:      make(map[string]*puzzleRecord),
		codeIndex:    make(map[string]string),
	}
	w.loadPuzzlesFromDisk()
	go w.loop()
	return w
}

func (w *WorkshopActor) now() time.Time {
	if w.nowFunc != nil {
		return w.nowFunc()
	}
	return time.Now()
}

func (w *WorkshopActor) send(msg workshopMsg) bool {
	select {
	case w.inbox <- msg:
		return true
	case <-w.stopped:
		return false
	}
}

func (w *WorkshopActor) SetNowFunc(fn func() time.Time) {
	done := make(chan struct{})
	if w.send(wMsgSetClock{fn: fn, done: done}) {
		select {
		case <-done:
		case <-w.stopped:
		}
	}
}

func (w *WorkshopActor) Stop() {
	w.stopOnce.Do(func() {
		done := make(chan struct{})
		select {
		case w.inbox <- wMsgStop{done: done}:
			<-done
		case <-w.stopped:
		}
	})
}

func (w *WorkshopActor) CastCelebration(playerID, playerName string, req domain.CastCelebrationRequest) domain.CastCelebrationResponse {
	ch := make(chan domain.CastCelebrationResponse, 1)
	if !w.send(wMsgCastCelebration{playerID: playerID, playerName: playerName, req: req, reply: ch}) {
		return domain.CastCelebrationResponse{Ok: false, Error: "workshop service stopped"}
	}
	select {
	case out := <-ch:
		return out
	case <-w.stopped:
		return domain.CastCelebrationResponse{Ok: false, Error: "workshop service stopped"}
	}
}

func (w *WorkshopActor) ClaimCelebration(playerID, playerName string, req domain.ClaimCelebrationRequest) domain.ClaimCelebrationResponse {
	ch := make(chan domain.ClaimCelebrationResponse, 1)
	if !w.send(wMsgClaimCelebration{playerID: playerID, playerName: playerName, req: req, reply: ch}) {
		return domain.ClaimCelebrationResponse{Ok: false, Error: "workshop service stopped"}
	}
	select {
	case out := <-ch:
		return out
	case <-w.stopped:
		return domain.ClaimCelebrationResponse{Ok: false, Error: "workshop service stopped"}
	}
}

func (w *WorkshopActor) ListCelebrations(cityID string) []domain.CityCelebrationEvent {
	ch := make(chan []domain.CityCelebrationEvent, 1)
	if !w.send(wMsgListCelebrations{cityID: cityID, reply: ch}) {
		return nil
	}
	select {
	case out := <-ch:
		return out
	case <-w.stopped:
		return nil
	}
}

func (w *WorkshopActor) CreatePuzzle(playerID, playerName string, req domain.CreatePuzzleRequest) domain.CreatePuzzleResponse {
	ch := make(chan domain.CreatePuzzleResponse, 1)
	if !w.send(wMsgCreatePuzzle{playerID: playerID, playerName: playerName, req: req, reply: ch}) {
		return domain.CreatePuzzleResponse{Ok: false, Error: "workshop service stopped"}
	}
	select {
	case out := <-ch:
		return out
	case <-w.stopped:
		return domain.CreatePuzzleResponse{Ok: false, Error: "workshop service stopped"}
	}
}

func (w *WorkshopActor) ListPuzzles(viewerID, code string) []domain.CityDefensePuzzle {
	ch := make(chan []domain.CityDefensePuzzle, 1)
	if !w.send(wMsgListPuzzles{viewerID: viewerID, code: code, reply: ch}) {
		return nil
	}
	select {
	case out := <-ch:
		return out
	case <-w.stopped:
		return nil
	}
}

func (w *WorkshopActor) RecordPuzzleClear(puzzleID, playerID, playerName string, isVerify bool, spiritSpent int) {
	if strings.TrimSpace(puzzleID) == "" {
		return
	}
	done := make(chan struct{})
	if w.send(wMsgRecordPuzzleClear{puzzleID: puzzleID, playerID: playerID, playerName: playerName, isVerify: isVerify, spiritSpent: spiritSpent, done: done}) {
		select {
		case <-done:
		case <-w.stopped:
		}
	}
}

func (w *WorkshopActor) LikePuzzle(playerID, puzzleID string) domain.LikePuzzleResponse {
	ch := make(chan domain.LikePuzzleResponse, 1)
	if !w.send(wMsgLikePuzzle{playerID: playerID, puzzleID: puzzleID, reply: ch}) {
		return domain.LikePuzzleResponse{Ok: false, Error: "workshop service stopped"}
	}
	select {
	case out := <-ch:
		return out
	case <-w.stopped:
		return domain.LikePuzzleResponse{Ok: false, Error: "workshop service stopped"}
	}
}

func (w *WorkshopActor) loop() {
	defer close(w.stopped)
	for raw := range w.inbox {
		switch m := raw.(type) {
		case wMsgCastCelebration:
			m.reply <- w.handleCastCelebration(m)
		case wMsgClaimCelebration:
			m.reply <- w.handleClaimCelebration(m)
		case wMsgListCelebrations:
			m.reply <- w.handleListCelebrations(m.cityID)
		case wMsgCreatePuzzle:
			m.reply <- w.handleCreatePuzzle(m)
		case wMsgListPuzzles:
			m.reply <- w.handleListPuzzles(m.viewerID, m.code)
		case wMsgRecordPuzzleClear:
			w.handleRecordPuzzleClear(m)
			close(m.done)
		case wMsgLikePuzzle:
			m.reply <- w.handleLikePuzzle(m)
		case wMsgSetClock:
			if m.fn != nil {
				w.nowFunc = m.fn
			} else {
				w.nowFunc = time.Now
			}
			close(m.done)
		case wMsgStop:
			w.persistPuzzlesToDisk()
			close(m.done)
			return
		}
	}
}

func (w *WorkshopActor) pruneExpiredCelebrations(nowUnix int64) {
	for id, rt := range w.celebrations {
		if rt.event.ExpiresAtUnix <= nowUnix {
			delete(w.celebrations, id)
		}
	}
}

func (w *WorkshopActor) handleCastCelebration(m wMsgCastCelebration) domain.CastCelebrationResponse {
	nowUnix := w.now().Unix()
	w.pruneExpiredCelebrations(nowUnix)

	spec, ok := domain.LookupCelebrationSpec(m.req.ItemID)
	if !ok {
		return domain.CastCelebrationResponse{Ok: false, Error: "未知的全城同乐气氛道具"}
	}
	cityActor, ok := w.hub.Get(strings.TrimSpace(m.req.CityID))
	if !ok {
		return domain.CastCelebrationResponse{Ok: false, Error: "目标城池不存在"}
	}

	// 单城同时活跃上限 5 场（防全屏特效刷屏卡顿，未扣道具直接拒绝）
	activeInCity := 0
	for _, rt := range w.celebrations {
		if rt.event.CityID == cityActor.Summary().CityID {
			activeInCity++
		}
	}
	if activeInCity >= domain.CelebrationMaxPerCity {
		return domain.CastCelebrationResponse{Ok: false, Error: "该城池当前喜庆演出已满 5 场，请稍后再燃放（未消耗道具）"}
	}

	if w.hub.Profiles() == nil {
		return domain.CastCelebrationResponse{Ok: false, Error: "档案服务未就绪"}
	}
	okUse, errMsg := w.hub.Profiles().ConsumeCelebrationItem(m.playerID, m.playerName, spec.ItemID)
	if !okUse {
		return domain.CastCelebrationResponse{Ok: false, Error: errMsg}
	}

	greeting := strings.TrimSpace(m.req.Greeting)
	if greeting == "" {
		greeting = "全城同乐，招财进宝，祝诸位城主大吉大利！"
	}
	w.seq++
	sum := cityActor.Summary()
	ev := domain.CityCelebrationEvent{
		EventID:       fmt.Sprintf("cel_%d_%d", nowUnix, w.seq),
		CityID:        sum.CityID,
		CityName:      sum.Name,
		HostPlayerID:  m.playerID,
		HostName:      m.playerName,
		ItemID:        spec.ItemID,
		Label:         spec.Label,
		Greeting:      greeting,
		SilverReward:  spec.SilverReward,
		CoinReward:    spec.CoinReward,
		CreatedAtUnix: nowUnix,
		ExpiresAtUnix: nowUnix + domain.CelebrationDurationSeconds,
	}
	w.celebrations[ev.EventID] = &celebrationRuntime{
		event:   ev,
		claimed: make(map[string]bool),
	}
	cityActor.BroadcastCelebration(ev)
	return domain.CastCelebrationResponse{
		Ok:      true,
		Event:   &ev,
		Message: fmt.Sprintf("已在【%s】燃放《%s》并登上《云间日报》头版，全城城主可沾喜气领礼！", sum.Name, spec.Label),
	}
}

func (w *WorkshopActor) handleClaimCelebration(m wMsgClaimCelebration) domain.ClaimCelebrationResponse {
	nowUnix := w.now().Unix()
	w.pruneExpiredCelebrations(nowUnix)
	rt, ok := w.celebrations[strings.TrimSpace(m.req.EventID)]
	if !ok {
		return domain.ClaimCelebrationResponse{Ok: false, Error: "该场全城同乐演出已结束或不存在"}
	}
	if rt.claimed[m.playerID] {
		return domain.ClaimCelebrationResponse{Ok: false, Error: "你已领取过本场同乐喜礼，请欣赏烟花演出吧"}
	}
	rt.claimed[m.playerID] = true
	rt.event.ClaimedCount++

	grantedCoins, usedCoins, capCoins := 0, 0, domain.CelebrationWeeklyCoinCap
	if w.hub.Profiles() != nil {
		grantedCoins, usedCoins, capCoins = w.hub.Profiles().CreditCelebrationClaim(m.playerID, m.playerName, rt.event.CoinReward)
	}
	// 若玩家传了自己城池 ID（或默认使用活动城池）则发一笔城建银两彩头
	silverGranted := int64(0)
	targetCityID := strings.TrimSpace(m.req.CityID)
	if targetCityID == "" {
		targetCityID = rt.event.CityID
	}
	if ca, found := w.hub.Get(targetCityID); found && grantedCoins > 0 {
		_, _, _, _ = ca.AdjustTreasury(rt.event.SilverReward, 0, 5, "", "", "")
		silverGranted = rt.event.SilverReward
	}
	msg := fmt.Sprintf("沾到【%s】的《%s》喜气！获 %d 两与福禄纪念币 +%d（本周同乐领币 %d/%d）。", rt.event.HostName, rt.event.Label, silverGranted, grantedCoins, usedCoins, capCoins)
	if grantedCoins == 0 {
		msg = fmt.Sprintf("已为【%s】的《%s》点赞助兴！本周同乐领币已达封顶 %d/%d（绝不逼蹲点）。", rt.event.HostName, rt.event.Label, usedCoins, capCoins)
	}
	return domain.ClaimCelebrationResponse{
		Ok:              true,
		SilverGranted:   silverGranted,
		CoinsGranted:    grantedCoins,
		WeeklyCoinsUsed: usedCoins,
		WeeklyCoinsCap:  capCoins,
		Message:         msg,
	}
}

func (w *WorkshopActor) handleListCelebrations(cityID string) []domain.CityCelebrationEvent {
	w.pruneExpiredCelebrations(w.now().Unix())
	filter := strings.TrimSpace(cityID)
	out := make([]domain.CityCelebrationEvent, 0, len(w.celebrations))
	for _, rt := range w.celebrations {
		if filter != "" && rt.event.CityID != filter {
			continue
		}
		out = append(out, rt.event)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAtUnix > out[j].CreatedAtUnix })
	return out
}

func (w *WorkshopActor) handleCreatePuzzle(m wMsgCreatePuzzle) domain.CreatePuzzleResponse {
	cityActor, ok := w.hub.Get(strings.TrimSpace(m.req.CityID))
	if !ok {
		return domain.CreatePuzzleResponse{Ok: false, Error: "目标城池不存在"}
	}
	snap := cityActor.Snapshot()
	if snap.OwnerID != "system" && snap.OwnerID != m.playerID && !snap.OpenBuild {
		return domain.CreatePuzzleResponse{Ok: false, Error: "仅主城主或开放城池可将城池拓扑固化为演阵考题"}
	}
	title := strings.TrimSpace(m.req.Title)
	if len([]rune(title)) < 2 || len([]rune(title)) > 24 {
		title = snap.Name + "·守城残局"
	}
	startSpirit := m.req.StartSpirit
	if startSpirit < 100 || startSpirit > 220 {
		startSpirit = 140
	}
	road := snap.DefenseSynergy.RoadPath
	if len(road) < 2 {
		return domain.CreatePuzzleResponse{Ok: false, Error: "城池道路过少，请先修筑至少 3 格连通道路"}
	}
	var prof domain.PlayerCommerceProfile
	if w.hub.Profiles() != nil {
		prof = w.hub.Profiles().GetProfile(m.playerID, m.playerName)
	}
	w.seq++
	nowUnix := w.now().Unix()
	pid := fmt.Sprintf("puz_%d_%d", nowUnix, w.seq)
	code := makePuzzleShareCode(w.seq, nowUnix)
	for attempts := 0; attempts < 32; attempts++ {
		if _, exists := w.codeIndex[code]; !exists {
			break
		}
		w.seq++
		code = makePuzzleShareCode(w.seq, nowUnix)
	}
	puz := domain.CityDefensePuzzle{
		PuzzleID:       pid,
		ShareCode:      code,
		Title:          title,
		Description:    strings.TrimSpace(m.req.Description),
		AuthorID:       m.playerID,
		AuthorName:     m.playerName,
		CityID:         snap.CityID,
		CityName:       snap.Name,
		Status:         "draft", // 自证可解铁律：必须作者亲自守过才自动转正为 published！
		SharedThemeID:  prof.EquippedTheme,
		LandmarkSkinID: prof.EquippedLandmarkSkin,
		VehicleSkinID:  prof.EquippedVehicleSkin,
		FormationVfxID: prof.EquippedFormationVfx,
		GridWidth:      snap.Width,
		GridHeight:     snap.Height,
		RoadPath:       append([]domain.Coord(nil), road...),
		Landmarks:      append([]domain.BattleLandmarkNode(nil), snap.DefenseSynergy.LandmarkNodes...),
		StartSpirit:    startSpirit,
		MaxWaves:       3,
		CreatedAtUnix:  nowUnix,
	}
	w.puzzles[pid] = &puzzleRecord{Puzzle: puz}
	w.codeIndex[code] = pid
	w.persistPuzzlesToDisk()
	return domain.CreatePuzzleResponse{
		Ok:      true,
		Puzzle:  &puz,
		Message: fmt.Sprintf("已固化城防考题《%s》（草稿 · 码 %s）：请亲自验题守过 3 波，通关后将自动发布至千城演阵坊！", title, code),
	}
}

func (w *WorkshopActor) handleListPuzzles(viewerID, code string) []domain.CityDefensePuzzle {
	c := strings.ToUpper(strings.TrimSpace(code))
	if c != "" {
		pid, ok := w.codeIndex[c]
		if !ok {
			return nil
		}
		rec := w.puzzles[pid]
		if rec == nil || (rec.Puzzle.Status != "published" && rec.Puzzle.AuthorID != viewerID) {
			return nil
		}
		return []domain.CityDefensePuzzle{clonePuzzle(rec.Puzzle)}
	}
	out := make([]domain.CityDefensePuzzle, 0, len(w.puzzles))
	for _, rec := range w.puzzles {
		if rec.Puzzle.Status == "published" || rec.Puzzle.AuthorID == viewerID {
			out = append(out, clonePuzzle(rec.Puzzle))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Status != out[j].Status {
			return out[i].Status == "published"
		}
		if out[i].LikeCount != out[j].LikeCount {
			return out[i].LikeCount > out[j].LikeCount
		}
		return out[i].CreatedAtUnix > out[j].CreatedAtUnix
	})
	return out
}

func (w *WorkshopActor) handleRecordPuzzleClear(m wMsgRecordPuzzleClear) {
	rec, ok := w.puzzles[strings.TrimSpace(m.puzzleID)]
	if !ok {
		return
	}
	nowUnix := w.now().Unix()
	if rec.Puzzle.Status == "draft" {
		// 自证可解：必须由作者本人亲手守过 3 波后才自动转正上架
		if m.playerID != "" && m.playerID == rec.Puzzle.AuthorID {
			rec.Puzzle.Status = "published"
			rec.Puzzle.PublishedAtUnix = nowUnix
		} else {
			return
		}
	}
	rec.Puzzle.ClearCount++
	if m.playerID != "" && !containsString(rec.Clearers, m.playerID) {
		rec.Clearers = append(rec.Clearers, m.playerID)
	}
	if m.spiritSpent > 0 && (rec.Puzzle.BestSpiritSpent == 0 || m.spiritSpent < rec.Puzzle.BestSpiritSpent) {
		rec.Puzzle.BestSpiritSpent = m.spiritSpent
		holder := strings.TrimSpace(m.playerName)
		if holder == "" {
			holder = m.playerID
		}
		rec.Puzzle.BestHolderName = holder
	}
	w.persistPuzzlesToDisk()
}

func (w *WorkshopActor) handleLikePuzzle(m wMsgLikePuzzle) domain.LikePuzzleResponse {
	rec, ok := w.puzzles[strings.TrimSpace(m.puzzleID)]
	if !ok || rec.Puzzle.Status != "published" {
		return domain.LikePuzzleResponse{Ok: false, Error: "考题尚未发布或不存在"}
	}
	if rec.Puzzle.AuthorID == m.playerID {
		return domain.LikePuzzleResponse{Ok: false, Error: "不能给自己的考题点赞"}
	}
	if !containsString(rec.Clearers, m.playerID) {
		return domain.LikePuzzleResponse{Ok: false, Error: "请先亲自通关该城防考题后再点赞"}
	}
	if containsString(rec.Likers, m.playerID) {
		return domain.LikePuzzleResponse{Ok: false, Error: "你已为该考题点过赞"}
	}
	rec.Likers = append(rec.Likers, m.playerID)
	rec.Puzzle.LikeCount++
	w.persistPuzzlesToDisk()
	return domain.LikePuzzleResponse{
		Ok:        true,
		PuzzleID:  rec.Puzzle.PuzzleID,
		LikeCount: rec.Puzzle.LikeCount,
		Message:   fmt.Sprintf("已为《%s》点赞（累计 %d 赞）！", rec.Puzzle.Title, rec.Puzzle.LikeCount),
	}
}

func makePuzzleShareCode(seq, unix int64) string {
	const alphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	n := uint64(unix*131 + seq*977 + 17)
	var b [6]byte
	b[0] = 'Z'
	b[1] = 'J'
	for i := 2; i < 6; i++ {
		b[i] = alphabet[n%uint64(len(alphabet))]
		n /= uint64(len(alphabet))
	}
	return string(b[:])
}

func clonePuzzle(p domain.CityDefensePuzzle) domain.CityDefensePuzzle {
	p.RoadPath = append([]domain.Coord(nil), p.RoadPath...)
	p.Landmarks = append([]domain.BattleLandmarkNode(nil), p.Landmarks...)
	return p
}

const workshopStoreSchemaVersion = 1

type workshopStoreEnvelope struct {
	SchemaVersion int             `json:"schemaVersion"`
	Puzzles       []*puzzleRecord `json:"puzzles"`
}

func decodePuzzleList(raw []byte) ([]*puzzleRecord, error) {
	var env workshopStoreEnvelope
	if err := json.Unmarshal(raw, &env); err == nil && (env.SchemaVersion > 0 || env.Puzzles != nil) {
		return env.Puzzles, nil
	}
	var legacy []*puzzleRecord
	if err := json.Unmarshal(raw, &legacy); err != nil {
		return nil, err
	}
	return legacy, nil
}

func (w *WorkshopActor) loadPuzzlesFromDisk() {
	if w.storePath == "" {
		return
	}
	var list []*puzzleRecord
	recovered, err := store.ReadFileWithBackup(w.storePath, func(raw []byte) error {
		decoded, decErr := decodePuzzleList(raw)
		if decErr != nil {
			return decErr
		}
		list = decoded
		return nil
	})
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("workshop_actor event=load_failed path=%s err=%v", w.storePath, err)
		}
		return
	}
	if recovered {
		log.Printf("workshop_actor event=recovered_from_backup path=%s", w.storePath)
	}
	for _, rec := range list {
		if rec != nil && rec.Puzzle.PuzzleID != "" {
			w.puzzles[rec.Puzzle.PuzzleID] = rec
			if rec.Puzzle.ShareCode != "" {
				w.codeIndex[rec.Puzzle.ShareCode] = rec.Puzzle.PuzzleID
			}
		}
	}
}

func (w *WorkshopActor) persistPuzzlesToDisk() {
	if w.storePath == "" {
		return
	}
	list := make([]*puzzleRecord, 0, len(w.puzzles))
	for _, rec := range w.puzzles {
		list = append(list, rec)
	}
	raw, err := json.MarshalIndent(workshopStoreEnvelope{
		SchemaVersion: workshopStoreSchemaVersion,
		Puzzles:       list,
	}, "", "  ")
	if err != nil {
		return
	}
	if err := store.WriteFileAtomic(w.storePath, raw); err != nil {
		log.Printf("workshop_actor event=persist_failed path=%s err=%v", w.storePath, err)
	}
}
