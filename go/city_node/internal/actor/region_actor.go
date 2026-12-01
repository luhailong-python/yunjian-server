package actor

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"city_node/internal/domain"
)

type regionMsg interface {
	isRegionMsg()
}

type rMsgCreateOrder struct {
	playerID   string
	playerName string
	req        domain.CreateTradeOrderRequest
	reply      chan domain.TradeOrderResponse
}
type rMsgAcceptOrder struct {
	playerID   string
	playerName string
	req        domain.AcceptTradeOrderRequest
	reply      chan domain.TradeOrderResponse
}
type rMsgCancelOrder struct {
	playerID string
	req      domain.CancelTradeOrderRequest
	reply    chan domain.TradeOrderResponse
}
type rMsgListOrders struct {
	reply chan []domain.TradeOrder
}
type rMsgNeighborAid struct {
	playerID   string
	playerName string
	req        domain.NeighborAidRequest
	reply      chan domain.NeighborAidResponse
}
type rMsgNeighborCharm struct {
	playerID   string
	playerName string
	req        domain.NeighborCharmRequest
	reply      chan domain.NeighborCharmResponse
}
type rMsgStop struct{ done chan struct{} }

func (rMsgCreateOrder) isRegionMsg()   {}
func (rMsgAcceptOrder) isRegionMsg()   {}
func (rMsgCancelOrder) isRegionMsg()   {}
func (rMsgListOrders) isRegionMsg()    {}
func (rMsgNeighborAid) isRegionMsg()   {}
func (rMsgNeighborCharm) isRegionMsg() {}
func (rMsgStop) isRegionMsg()          {}

// RegionWorldActor 独立串行管理全服大区商贸托管单、繁荣度排行与邻城灾情驰援，彻底避免跨城并发双花与死锁
type RegionWorldActor struct {
	hub      *CityHub
	inbox    chan regionMsg
	stopped  chan struct{}
	stopOnce sync.Once

	orders map[string]domain.TradeOrder
	seq    int64
}

func NewRegionWorldActor(hub *CityHub) *RegionWorldActor {
	r := &RegionWorldActor{
		hub:     hub,
		inbox:   make(chan regionMsg, 128),
		stopped: make(chan struct{}),
		orders:  make(map[string]domain.TradeOrder),
	}
	go r.loop()
	return r
}

func (r *RegionWorldActor) send(msg regionMsg) bool {
	select {
	case r.inbox <- msg:
		return true
	case <-r.stopped:
		return false
	}
}

func (r *RegionWorldActor) Stop() {
	r.stopOnce.Do(func() {
		done := make(chan struct{})
		select {
		case r.inbox <- rMsgStop{done: done}:
			<-done
		case <-r.stopped:
		}
	})
}

func (r *RegionWorldActor) ListOpenOrders() []domain.TradeOrder {
	ch := make(chan []domain.TradeOrder, 1)
	if !r.send(rMsgListOrders{reply: ch}) {
		return nil
	}
	select {
	case out := <-ch:
		return out
	case <-r.stopped:
		return nil
	}
}

func (r *RegionWorldActor) CreateOrder(playerID, playerName string, req domain.CreateTradeOrderRequest) domain.TradeOrderResponse {
	ch := make(chan domain.TradeOrderResponse, 1)
	if !r.send(rMsgCreateOrder{playerID: playerID, playerName: playerName, req: req, reply: ch}) {
		return domain.TradeOrderResponse{Ok: false, Error: "region service stopped"}
	}
	select {
	case out := <-ch:
		return out
	case <-r.stopped:
		return domain.TradeOrderResponse{Ok: false, Error: "region service stopped"}
	}
}

func (r *RegionWorldActor) AcceptOrder(playerID, playerName string, req domain.AcceptTradeOrderRequest) domain.TradeOrderResponse {
	ch := make(chan domain.TradeOrderResponse, 1)
	if !r.send(rMsgAcceptOrder{playerID: playerID, playerName: playerName, req: req, reply: ch}) {
		return domain.TradeOrderResponse{Ok: false, Error: "region service stopped"}
	}
	select {
	case out := <-ch:
		return out
	case <-r.stopped:
		return domain.TradeOrderResponse{Ok: false, Error: "region service stopped"}
	}
}

func (r *RegionWorldActor) CancelOrder(playerID string, req domain.CancelTradeOrderRequest) domain.TradeOrderResponse {
	ch := make(chan domain.TradeOrderResponse, 1)
	if !r.send(rMsgCancelOrder{playerID: playerID, req: req, reply: ch}) {
		return domain.TradeOrderResponse{Ok: false, Error: "region service stopped"}
	}
	select {
	case out := <-ch:
		return out
	case <-r.stopped:
		return domain.TradeOrderResponse{Ok: false, Error: "region service stopped"}
	}
}

func (r *RegionWorldActor) SendNeighborAid(playerID, playerName string, req domain.NeighborAidRequest) domain.NeighborAidResponse {
	ch := make(chan domain.NeighborAidResponse, 1)
	if !r.send(rMsgNeighborAid{playerID: playerID, playerName: playerName, req: req, reply: ch}) {
		return domain.NeighborAidResponse{Ok: false, Error: "region service stopped"}
	}
	select {
	case out := <-ch:
		return out
	case <-r.stopped:
		return domain.NeighborAidResponse{Ok: false, Error: "region service stopped"}
	}
}

func (r *RegionWorldActor) SendNeighborCharm(playerID, playerName string, req domain.NeighborCharmRequest) domain.NeighborCharmResponse {
	ch := make(chan domain.NeighborCharmResponse, 1)
	if !r.send(rMsgNeighborCharm{playerID: playerID, playerName: playerName, req: req, reply: ch}) {
		return domain.NeighborCharmResponse{Ok: false, Error: "region service stopped"}
	}
	select {
	case out := <-ch:
		return out
	case <-r.stopped:
		return domain.NeighborCharmResponse{Ok: false, Error: "region service stopped"}
	}
}

// BuildWorldSnapshot 返回全大区城池坐标、繁荣度排行与跨城商贸挂单
func (r *RegionWorldActor) BuildWorldSnapshot() domain.RegionWorldResponse {
	cities := r.hub.ListSummaries()
	rankings := make([]domain.CitySummary, len(cities))
	copy(rankings, cities)
	sort.Slice(rankings, func(i, j int) bool {
		si := rankings[i].Population*2 + rankings[i].BuildingCount*15 + rankings[i].Honor*8
		sj := rankings[j].Population*2 + rankings[j].BuildingCount*15 + rankings[j].Honor*8
		if si != sj {
			return si > sj
		}
		return rankings[i].Treasury > rankings[j].Treasury
	})
	return domain.RegionWorldResponse{
		Ok:       true,
		Cities:   cities,
		Rankings: rankings,
		Orders:   r.ListOpenOrders(),
	}
}

func (r *RegionWorldActor) loop() {
	defer close(r.stopped)
	for raw := range r.inbox {
		switch m := raw.(type) {
		case rMsgListOrders:
			out := make([]domain.TradeOrder, 0, len(r.orders))
			for _, o := range r.orders {
				if o.Status == "open" {
					out = append(out, o)
				}
			}
			sort.Slice(out, func(i, j int) bool { return out[i].CreatedAtUnix > out[j].CreatedAtUnix })
			m.reply <- out
		case rMsgCreateOrder:
			m.reply <- r.handleCreateOrder(m)
		case rMsgAcceptOrder:
			m.reply <- r.handleAcceptOrder(m)
		case rMsgCancelOrder:
			m.reply <- r.handleCancelOrder(m)
		case rMsgNeighborAid:
			m.reply <- r.handleNeighborAid(m)
		case rMsgNeighborCharm:
			m.reply <- r.handleNeighborCharm(m)
		case rMsgStop:
			close(m.done)
			return
		}
	}
}

func (r *RegionWorldActor) handleCreateOrder(m rMsgCreateOrder) domain.TradeOrderResponse {
	resType := strings.ToLower(strings.TrimSpace(m.req.ResourceType))
	if resType != "power" && resType != "water" && resType != "silver_pack" {
		return domain.TradeOrderResponse{Ok: false, Error: "资源类型仅支持 power / water / silver_pack"}
	}
	if m.req.Amount <= 0 || m.req.Amount > 50000 || m.req.PriceSilver <= 0 || m.req.PriceSilver > 500000 {
		return domain.TradeOrderResponse{Ok: false, Error: "挂单数量或价格超出范围"}
	}
	sellerCity, ok := r.hub.Get(m.req.SellerCityID)
	if !ok {
		return domain.TradeOrderResponse{Ok: false, Error: "卖方城池不存在"}
	}
	snap := sellerCity.Snapshot()
	if snap.OwnerID != "system" && snap.OwnerID != m.playerID && !snap.OpenBuild {
		return domain.TradeOrderResponse{Ok: false, Error: "仅主城主或开放城池可发布跨城商单"}
	}

	// 托管押金 / 预扣，杜绝凭空刷单
	escrow := int64(200)
	if resType == "silver_pack" {
		escrow = int64(m.req.Amount)
	}
	okDeb, errMsg, _, _ := sellerCity.AdjustTreasury(-escrow, 0, 0, "", "", "")
	if !okDeb {
		return domain.TradeOrderResponse{Ok: false, Error: "卖方城池托管资金不足：" + errMsg}
	}

	r.seq++
	order := domain.TradeOrder{
		OrderID:        fmt.Sprintf("ord_%d_%d", time.Now().Unix(), r.seq),
		SellerCityID:   snap.CityID,
		SellerCityName: snap.Name,
		SellerPlayerID: m.playerID,
		SellerName:     m.playerName,
		ResourceType:   resType,
		Amount:         m.req.Amount,
		PriceSilver:    m.req.PriceSilver,
		Status:         "open",
		CreatedAtUnix:  time.Now().Unix(),
	}
	r.orders[order.OrderID] = order
	return domain.TradeOrderResponse{Ok: true, Order: &order}
}

func (r *RegionWorldActor) handleAcceptOrder(m rMsgAcceptOrder) domain.TradeOrderResponse {
	order, ok := r.orders[m.req.OrderID]
	if !ok || order.Status != "open" {
		return domain.TradeOrderResponse{Ok: false, Error: "商单不存在或已被成交"}
	}
	if order.SellerCityID == m.req.BuyerCityID {
		return domain.TradeOrderResponse{Ok: false, Error: "不能购买本城发布的商单"}
	}
	buyerCity, ok := r.hub.Get(m.req.BuyerCityID)
	if !ok {
		return domain.TradeOrderResponse{Ok: false, Error: "买方城池不存在"}
	}
	sellerCity, ok := r.hub.Get(order.SellerCityID)
	if !ok {
		return domain.TradeOrderResponse{Ok: false, Error: "卖方城池已离线"}
	}

	// 1. 买方实付银两
	okBuy, errMsg, _, _ := buyerCity.AdjustTreasury(-order.PriceSilver, 0, 15,
		"跨城商路履约",
		fmt.Sprintf("本城以 %d 两向【%s】购入 %s × %d，城池繁荣荣誉 +15。", order.PriceSilver, order.SellerCityName, order.ResourceType, order.Amount),
		"illustration-planning",
	)
	if !okBuy {
		return domain.TradeOrderResponse{Ok: false, Error: "买方城池银两不足：" + errMsg}
	}

	// 2. 若购入银两支援包或水电补贴，折算补给入买方国库，并将货款 + 押金返还卖方
	buyerSubsidy := int64(order.Amount * 4)
	if order.ResourceType == "silver_pack" {
		buyerSubsidy = int64(order.Amount)
	}
	_, _, _, _ = buyerCity.AdjustTreasury(buyerSubsidy, 0, 0, "", "", "")

	sellerReturn := order.PriceSilver + 200
	if order.ResourceType == "silver_pack" {
		sellerReturn = order.PriceSilver
	}
	_, _, _, _ = sellerCity.AdjustTreasury(sellerReturn, 0, 20,
		"跨城贸易成交",
		fmt.Sprintf("【%s】履约购入本城 %s × %d，入账 %d 两，荣誉 +20。", buyerCity.Summary().Name, order.ResourceType, order.Amount, sellerReturn),
		"illustration-worldnews",
	)

	order.Status = "filled"
	r.orders[order.OrderID] = order
	buyerCity.MarkSocialAction()
	sellerCity.MarkSocialAction()
	if r.hub.Profiles() != nil {
		r.hub.Profiles().GrantJourneyXP(m.playerID, m.playerName, 40, 15)
	}
	return domain.TradeOrderResponse{Ok: true, Order: &order}
}

func (r *RegionWorldActor) handleCancelOrder(m rMsgCancelOrder) domain.TradeOrderResponse {
	order, ok := r.orders[m.req.OrderID]
	if !ok || order.Status != "open" {
		return domain.TradeOrderResponse{Ok: false, Error: "商单不可撤销"}
	}
	if order.SellerPlayerID != m.playerID {
		return domain.TradeOrderResponse{Ok: false, Error: "仅挂单人可撤单"}
	}
	refund := int64(200)
	if order.ResourceType == "silver_pack" {
		refund = int64(order.Amount)
	}
	if sellerCity, ok := r.hub.Get(order.SellerCityID); ok {
		_, _, _, _ = sellerCity.AdjustTreasury(refund, 0, 0, "", "", "")
	}
	order.Status = "cancelled"
	r.orders[order.OrderID] = order
	return domain.TradeOrderResponse{Ok: true, Order: &order}
}

func (r *RegionWorldActor) handleNeighborAid(m rMsgNeighborAid) domain.NeighborAidResponse {
	if m.req.FromCityID == m.req.TargetCityID {
		return domain.NeighborAidResponse{Ok: false, Error: "不能向自己发起跨城驰援"}
	}
	fromCity, ok := r.hub.Get(m.req.FromCityID)
	if !ok {
		return domain.NeighborAidResponse{Ok: false, Error: "出发城池不存在"}
	}
	targetCity, ok := r.hub.Get(m.req.TargetCityID)
	if !ok {
		return domain.NeighborAidResponse{Ok: false, Error: "目标城池不存在"}
	}
	gift := m.req.SilverGift
	if gift < 0 {
		gift = 0
	}
	if gift > 20000 {
		gift = 20000
	}
	if gift > 0 {
		okDeb, errMsg, _, _ := fromCity.AdjustTreasury(-gift, 0, 0, "", "", "")
		if !okDeb {
			return domain.NeighborAidResponse{Ok: false, Error: errMsg}
		}
	}
	ext := targetCity.ApplyNeighborAid(fromCity.Summary().Name, m.playerName, gift)
	honor := 25 + ext*20 + int(gift/500)*5
	_, _, _, _ = fromCity.AdjustTreasury(0, 0, honor,
		"驰援邻城义举",
		fmt.Sprintf("本城驰援【%s】扑灭 %d 处灾情并赈济 %d 两，全区传颂，荣誉 +%d！", targetCity.Summary().Name, ext, gift, honor),
		"illustration-recovery",
	)
	fromCity.MarkSocialAction()
	if r.hub.Profiles() != nil {
		r.hub.Profiles().GrantJourneyXP(m.playerID, m.playerName, 45, 20)
	}
	return domain.NeighborAidResponse{
		Ok:                true,
		ExtinguishedCount: ext,
		HonorGranted:      honor,
		Message:           fmt.Sprintf("已驰援【%s】，扑灭 %d 处灾情，获荣誉 +%d", targetCity.Summary().Name, ext, honor),
	}
}

func (r *RegionWorldActor) handleNeighborCharm(m rMsgNeighborCharm) domain.NeighborCharmResponse {
	if m.req.FromCityID == m.req.TargetCityID {
		return domain.NeighborCharmResponse{Ok: false, Error: "不能给自己城池贴串门招财符，去邻城串串门吧"}
	}
	fromCity, ok := r.hub.Get(m.req.FromCityID)
	if !ok {
		return domain.NeighborCharmResponse{Ok: false, Error: "出发城池不存在"}
	}
	targetCity, ok := r.hub.Get(m.req.TargetCityID)
	if !ok {
		return domain.NeighborCharmResponse{Ok: false, Error: "目标城池不存在"}
	}
	fromName := fromCity.Summary().Name
	targetName := targetCity.Summary().Name
	charmCount, _ := targetCity.ApplyNeighborCharm(fromName, m.playerName, m.req.Greeting)
	const selfBonus int64 = 200
	const honor = 15
	const jxp = 30
	_, _, _, _ = fromCity.AdjustTreasury(selfBonus, 0, honor, "", "", "")
	fromCity.MarkSocialAction()
	if r.hub.Profiles() != nil {
		r.hub.Profiles().GrantJourneyXP(m.playerID, m.playerName, jxp, 15)
	}
	return domain.NeighborCharmResponse{
		Ok:               true,
		HonorGranted:     honor,
		SilverBonus:      selfBonus,
		JourneyXpGranted: jxp,
		Message:          fmt.Sprintf("已赴【%s】串门贴上招财纳福符（该城累计 %d 枚），本城喜得 %d 两与荣誉 +%d，游历经验 +%d！", targetName, charmCount, selfBonus, honor, jxp),
	}
}
