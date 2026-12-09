package server

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"city_node/internal/actor"
	"city_node/internal/auth"
	"city_node/internal/domain"
	"city_node/internal/ws"
)

// Server 提供跨平台 HTTP API + RFC 6455 WebSocket 接入（兼容 PC/Android/iOS/WebGL/微信小游戏）
type Server struct {
	nodeID        string
	publicWsURL   string
	defenseBaseURL string
	tokens        *auth.TokenManager
	hub           *actor.CityHub
	mux           *http.ServeMux
	sessionSeq    atomic.Int64
}

func NewServer(nodeID, publicWsURL string, tokens *auth.TokenManager, hub *actor.CityHub) *Server {
	s := &Server{
		nodeID:         nodeID,
		publicWsURL:    publicWsURL,
		defenseBaseURL: "http://127.0.0.1:18081",
		tokens:         tokens,
		hub:            hub,
		mux:            http.NewServeMux(),
	}
	s.registerRoutes()
	return s
}

func (s *Server) SetDefenseBaseURL(u string) {
	if strings.TrimSpace(u) != "" {
		s.defenseBaseURL = strings.TrimRight(strings.TrimSpace(u), "/")
	}
}

func (s *Server) Handler() http.Handler {
	return withCORS(s.mux)
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("/healthz", s.handleHealth)
	s.mux.HandleFunc("/api/v1/auth/login", s.handleLogin)
	s.mux.HandleFunc("/api/v1/cities", s.handleCities)
	s.mux.HandleFunc("/api/v1/cities/", s.handleCityByID)
	s.mux.HandleFunc("/api/v1/world/region", s.handleRegionWorld)
	s.mux.HandleFunc("/api/v1/world/orders", s.handleTradeOrders)
	s.mux.HandleFunc("/api/v1/world/orders/accept", s.handleAcceptTradeOrder)
	s.mux.HandleFunc("/api/v1/world/orders/cancel", s.handleCancelTradeOrder)
	s.mux.HandleFunc("/api/v1/world/aid", s.handleNeighborAid)
	s.mux.HandleFunc("/api/v1/world/charm", s.handleNeighborCharm)
	s.mux.HandleFunc("/api/v1/world/celebrations", s.handleListCelebrations)
	s.mux.HandleFunc("/api/v1/world/celebrate", s.handleCastCelebration)
	s.mux.HandleFunc("/api/v1/world/celebrate/claim", s.handleClaimCelebration)
	s.mux.HandleFunc("/api/v1/profile/commerce", s.handleProfileCommerce)
	s.mux.HandleFunc("/api/v1/profile/equip", s.handleProfileEquip)
	s.mux.HandleFunc("/api/v1/profile/unlock", s.handleProfileUnlock)
	s.mux.HandleFunc("/api/v1/profile/journey/claim", s.handleProfileClaimJourney)
	s.mux.HandleFunc("/api/v1/profile/journey/select", s.handleProfileSelectJourneyBook)
	s.mux.HandleFunc("/api/v1/profile/series/buy", s.handleProfileBuySeries)
	s.mux.HandleFunc("/api/v1/profile/rewarded-ad", s.handleProfileRewardedAd)
	s.mux.HandleFunc("/api/v1/profile/gift", s.handleProfileGift)
	s.mux.HandleFunc("/api/v1/profile/gift/revoke", s.handleProfileRevokeGift)
	s.mux.HandleFunc("/api/v1/season/current", s.handleSeasonCurrent)
	s.mux.HandleFunc("/api/v1/profile/season/recall", s.handleProfileSeasonRecall)
	s.mux.HandleFunc("/api/v1/workshop/puzzles", s.handleWorkshopPuzzles)
	s.mux.HandleFunc("/api/v1/workshop/puzzles/like", s.handleWorkshopLikePuzzle)
	s.mux.HandleFunc("/api/v1/internal/defense-settle", s.handleDefenseSettle)
	s.mux.HandleFunc("/ws/city", s.handleCityWebSocket)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	act := domain.ResolveActiveSeason(time.Now())
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"node_id":     s.nodeID,
		"service":     "yunjian-city-node",
		"version":     "0.5.0",
		"season_term": act.SeasonTerm,
		"season_id":   act.Theme.SeasonID,
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, domain.LoginResponse{Ok: false, Error: "method not allowed"})
		return
	}
	var req domain.LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, domain.LoginResponse{Ok: false, Error: "invalid json body"})
		return
	}
	tok, claims, err := s.tokens.IssueWithAvatar(req.Account, req.Nickname, req.Platform, req.AvatarID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, domain.LoginResponse{Ok: false, Error: err.Error()})
		return
	}
	wsURL := s.publicWsURL
	if wsURL == "" {
		scheme := "ws"
		if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			scheme = "wss"
		}
		wsURL = fmt.Sprintf("%s://%s/ws/city", scheme, r.Host)
	}
	log.Printf("city_node event=login_ok player_id=%s avatar=%s platform=%s", claims.PlayerID, claims.AvatarID, claims.Platform)
	writeJSON(w, http.StatusOK, domain.LoginResponse{
		Ok:            true,
		Token:         tok,
		PlayerID:      claims.PlayerID,
		Nickname:      claims.Nickname,
		AvatarID:      claims.AvatarID,
		WsURL:         wsURL,
		DefenseURL:    s.defenseBaseURL,
		ServerVersion: "yunjian-city-node/0.3.0",
	})
}

func (s *Server) handleCities(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, domain.ListCitiesResponse{
			Ok:     true,
			Cities: s.hub.ListSummaries(),
		})
	case http.MethodPost:
		claims, ok := s.requireAuth(w, r)
		if !ok {
			return
		}
		var req domain.CreateCityRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, domain.CreateCityResponse{Ok: false, Error: "invalid json body"})
			return
		}
		name := strings.TrimSpace(req.Name)
		if name == "" {
			name = claims.Nickname + "的云间城"
		}
		// 整理便利地契额度校验（免费 2 座，使用城池地契最多扩至 6 座，0 战力加成）
		maxCities := domain.BaseFreeCitySlots
		if s.hub.Profiles() != nil {
			prof := s.hub.Profiles().GetProfile(claims.PlayerID, claims.Nickname)
			maxCities += prof.ExtraCitySlots
		}
		if owned := s.hub.CountCitiesByOwner(claims.PlayerID); owned >= maxCities {
			writeJSON(w, http.StatusBadRequest, domain.CreateCityResponse{
				Ok:    false,
				Error: fmt.Sprintf("城池存档位已满（当前 %d/%d 座，可在雅集使用「城池地契」最多扩至 6 座）", owned, maxCities),
			})
			return
		}
		summary := s.hub.CreateCity(name, claims.PlayerID, claims.Nickname, req.Width, req.Height)
		log.Printf("city_node event=city_created city_id=%s owner_id=%s", summary.CityID, claims.PlayerID)
		writeJSON(w, http.StatusCreated, domain.CreateCityResponse{Ok: true, City: &summary})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
	}
}

func (s *Server) handleCityByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	cityID := strings.TrimPrefix(r.URL.Path, "/api/v1/cities/")
	cityID = strings.Trim(cityID, "/")
	cityActor, ok := s.hub.Get(cityID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "city not found"})
		return
	}
	writeJSON(w, http.StatusOK, cityActor.Snapshot())
}

func (s *Server) handleCityWebSocket(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.URL.Query().Get("token"))
	cityID := strings.TrimSpace(r.URL.Query().Get("cityId"))

	var claims auth.Claims
	var authed bool
	if token != "" {
		c, err := s.tokens.Verify(token)
		if err != nil {
			http.Error(w, "unauthorized: "+err.Error(), http.StatusUnauthorized)
			return
		}
		claims = c
		authed = true
	}

	conn, err := ws.Upgrade(w, r)
	if err != nil {
		log.Printf("city_node event=ws_upgrade_failed err=%v", err)
		return
	}
	defer conn.Close()

	sid := fmt.Sprintf("s_%d", s.sessionSeq.Add(1))
	session := &actor.Session{
		SessionID: sid,
		PlayerID:  claims.PlayerID,
		Nickname:  claims.Nickname,
		AvatarID:  claims.AvatarID,
		Outbound:  make(chan string, 128),
	}

	writeDone := make(chan struct{})
	go func() {
		defer close(writeDone)
		for frame := range session.Outbound {
			if err := conn.WriteText(frame); err != nil {
				return
			}
		}
	}()

	var joinedCity *actor.CityActor
	defer func() {
		if joinedCity != nil {
			joinedCity.Leave(session.SessionID)
		}
		close(session.Outbound)
		<-writeDone
	}()

	if authed && cityID != "" {
		if ca, ok := s.hub.Get(cityID); ok {
			joinedCity = ca
			joinedCity.Join(session)
		}
	}

	for {
		raw, err := conn.ReadText()
		if err != nil {
			return
		}
		var env domain.WsEnvelope
		if err := json.Unmarshal([]byte(raw), &env); err != nil {
			continue
		}

		switch env.Type {
		case "join_city":
			var p domain.JoinCityPayload
			if err := json.Unmarshal([]byte(env.PayloadJSON), &p); err != nil {
				continue
			}
			if !authed && p.Token != "" {
				c, err := s.tokens.Verify(p.Token)
				if err != nil {
					return
				}
				claims = c
				authed = true
				session.PlayerID = c.PlayerID
				session.Nickname = c.Nickname
				session.AvatarID = c.AvatarID
			}
			if !authed {
				return
			}
			targetID := p.CityID
			if targetID == "" {
				targetID = env.CityID
			}
			if joinedCity != nil {
				if targetID == cityID {
					continue
				}
				joinedCity.Leave(session.SessionID)
				joinedCity = nil
			}
			if ca, ok := s.hub.Get(targetID); ok {
				cityID = targetID
				joinedCity = ca
				joinedCity.Join(session)
			}
		case "place_building":
			if joinedCity == nil {
				continue
			}
			var p domain.PlaceBuildingPayload
			if err := json.Unmarshal([]byte(env.PayloadJSON), &p); err == nil {
				joinedCity.PlaceBuilding(session, p)
			}
		case "place_zone":
			if joinedCity == nil {
				continue
			}
			var p domain.PlaceZonePayload
			if err := json.Unmarshal([]byte(env.PayloadJSON), &p); err == nil {
				joinedCity.PlaceZone(session, p)
			}
		case "place_underground":
			if joinedCity == nil {
				continue
			}
			var p domain.PlaceUndergroundPayload
			if err := json.Unmarshal([]byte(env.PayloadJSON), &p); err == nil {
				joinedCity.PlaceUnderground(session, p)
			}
		case "edit_terrain":
			if joinedCity == nil {
				continue
			}
			var p domain.EditTerrainPayload
			if err := json.Unmarshal([]byte(env.PayloadJSON), &p); err == nil {
				joinedCity.EditTerrain(session, p)
			}
		case "bulldoze":
			if joinedCity == nil {
				continue
			}
			var p domain.BulldozePayload
			if err := json.Unmarshal([]byte(env.PayloadJSON), &p); err == nil {
				joinedCity.Bulldoze(session, p)
			}
		case "set_budget":
			if joinedCity == nil {
				continue
			}
			var p domain.SetBudgetPayload
			if err := json.Unmarshal([]byte(env.PayloadJSON), &p); err == nil {
				joinedCity.SetBudget(session, p)
			}
		case "trigger_disaster":
			if joinedCity == nil {
				continue
			}
			var p domain.TriggerDisasterPayload
			if err := json.Unmarshal([]byte(env.PayloadJSON), &p); err == nil {
				joinedCity.TriggerDisaster(session, p)
			}
		case "dispatch_emergency":
			if joinedCity == nil {
				continue
			}
			var p domain.DispatchEmergencyPayload
			if err := json.Unmarshal([]byte(env.PayloadJSON), &p); err == nil {
				joinedCity.DispatchEmergency(session, p)
			}
		case "chat_send":
			if joinedCity == nil {
				continue
			}
			var p domain.ChatPayload
			if err := json.Unmarshal([]byte(env.PayloadJSON), &p); err == nil {
				joinedCity.Chat(session, p.Text)
			}
		case "send_emote":
			if joinedCity == nil {
				continue
			}
			var p domain.QuickEmotePayload
			if err := json.Unmarshal([]byte(env.PayloadJSON), &p); err == nil {
				joinedCity.QuickEmote(session, p.EmoteID)
			}
		case "set_member_role":
			if joinedCity == nil {
				continue
			}
			var p domain.SetMemberRolePayload
			if err := json.Unmarshal([]byte(env.PayloadJSON), &p); err == nil {
				joinedCity.SetMemberRole(session, p)
			}
		case "set_open_build":
			if joinedCity == nil {
				continue
			}
			var p domain.SetOpenBuildPayload
			if err := json.Unmarshal([]byte(env.PayloadJSON), &p); err == nil {
				joinedCity.SetOpenBuild(session, p)
			}
		case "update_avatar":
			if joinedCity == nil {
				continue
			}
			var p domain.UpdateAvatarPayload
			if err := json.Unmarshal([]byte(env.PayloadJSON), &p); err == nil {
				joinedCity.UpdateAvatar(session, p.AvatarID)
			}
		case "cursor_move":
			if joinedCity == nil {
				continue
			}
			var p domain.CursorMovePayload
			if err := json.Unmarshal([]byte(env.PayloadJSON), &p); err == nil {
				joinedCity.CursorMove(session, p.X, p.Y)
			}
		}
	}
}

func (s *Server) handleRegionWorld(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	writeJSON(w, http.StatusOK, s.hub.Region().BuildWorldSnapshot())
}

func (s *Server) handleTradeOrders(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, domain.ListTradeOrdersResponse{
			Ok:     true,
			Orders: s.hub.Region().ListOpenOrders(),
		})
	case http.MethodPost:
		claims, ok := s.requireAuth(w, r)
		if !ok {
			return
		}
		var req domain.CreateTradeOrderRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, domain.TradeOrderResponse{Ok: false, Error: "invalid json body"})
			return
		}
		resp := s.hub.Region().CreateOrder(claims.PlayerID, claims.Nickname, req)
		code := http.StatusOK
		if !resp.Ok {
			code = http.StatusBadRequest
		}
		writeJSON(w, code, resp)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
	}
}

func (s *Server) handleAcceptTradeOrder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	claims, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	var req domain.AcceptTradeOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, domain.TradeOrderResponse{Ok: false, Error: "invalid json body"})
		return
	}
	resp := s.hub.Region().AcceptOrder(claims.PlayerID, claims.Nickname, req)
	code := http.StatusOK
	if !resp.Ok {
		code = http.StatusBadRequest
	}
	writeJSON(w, code, resp)
}

func (s *Server) handleCancelTradeOrder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	claims, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	var req domain.CancelTradeOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, domain.TradeOrderResponse{Ok: false, Error: "invalid json body"})
		return
	}
	resp := s.hub.Region().CancelOrder(claims.PlayerID, req)
	code := http.StatusOK
	if !resp.Ok {
		code = http.StatusBadRequest
	}
	writeJSON(w, code, resp)
}

func (s *Server) handleNeighborAid(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	claims, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	var req domain.NeighborAidRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, domain.NeighborAidResponse{Ok: false, Error: "invalid json body"})
		return
	}
	resp := s.hub.Region().SendNeighborAid(claims.PlayerID, claims.Nickname, req)
	code := http.StatusOK
	if !resp.Ok {
		code = http.StatusBadRequest
	}
	writeJSON(w, code, resp)
}

func (s *Server) handleNeighborCharm(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	claims, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	var req domain.NeighborCharmRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, domain.NeighborCharmResponse{Ok: false, Error: "invalid json body"})
		return
	}
	resp := s.hub.Region().SendNeighborCharm(claims.PlayerID, claims.Nickname, req)
	code := http.StatusOK
	if !resp.Ok {
		code = http.StatusBadRequest
	}
	writeJSON(w, code, resp)
}

func (s *Server) handleProfileCommerce(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	claims, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, s.hub.Profiles().BuildCommerceResponseForPlatform(claims.PlayerID, claims.Nickname, claims.Platform))
}

func (s *Server) handleProfileEquip(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	claims, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	var req domain.EquipCosmeticRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, domain.ProfileCommerceResponse{Ok: false, Error: "invalid json body"})
		return
	}
	resp := s.hub.Profiles().Equip(claims.PlayerID, claims.Nickname, req)
	if resp.Ok && resp.Profile != nil && strings.EqualFold(req.Category, "theme") && resp.Profile.ShareThemeInRoom {
		for _, cs := range s.hub.ListSummaries() {
			if cs.OwnerID == claims.PlayerID {
				if ca, found := s.hub.Get(cs.CityID); found {
					ca.SetSharedTheme(resp.Profile.EquippedTheme)
				}
			}
		}
	}
	code := http.StatusOK
	if !resp.Ok {
		code = http.StatusBadRequest
	}
	writeJSON(w, code, resp)
}

func (s *Server) handleProfileUnlock(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	claims, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	var req domain.UnlockCommerceItemRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, domain.ProfileCommerceResponse{Ok: false, Error: "invalid json body"})
		return
	}
	resp := s.hub.Profiles().UnlockForPlatform(claims.PlayerID, claims.Nickname, claims.Platform, req)
	code := http.StatusOK
	if !resp.Ok {
		code = http.StatusBadRequest
	}
	writeJSON(w, code, resp)
}

func (s *Server) handleProfileSelectJourneyBook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	claims, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	var req domain.SelectJourneyBookRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, domain.ProfileCommerceResponse{Ok: false, Error: "invalid json body"})
		return
	}
	resp := s.hub.Profiles().SelectJourneyBook(claims.PlayerID, claims.Nickname, req.BookID)
	code := http.StatusOK
	if !resp.Ok {
		code = http.StatusBadRequest
	}
	writeJSON(w, code, resp)
}

func (s *Server) handleProfileBuySeries(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	claims, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	var req domain.BuySeriesBundleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, domain.ProfileCommerceResponse{Ok: false, Error: "invalid json body"})
		return
	}
	resp := s.hub.Profiles().BuySeriesBundle(claims.PlayerID, claims.Nickname, claims.Platform, req)
	code := http.StatusOK
	if !resp.Ok {
		code = http.StatusBadRequest
	}
	writeJSON(w, code, resp)
}

func (s *Server) handleProfileClaimJourney(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	claims, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	var req domain.ClaimJourneyTierRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, domain.ProfileCommerceResponse{Ok: false, Error: "invalid json body"})
		return
	}
	resp := s.hub.Profiles().ClaimJourneyTier(claims.PlayerID, claims.Nickname, req)
	code := http.StatusOK
	if !resp.Ok {
		code = http.StatusBadRequest
	}
	writeJSON(w, code, resp)
}

func (s *Server) handleProfileRewardedAd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	claims, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	var req domain.VoluntaryRewardedAdRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, domain.VoluntaryRewardedAdResponse{Ok: false, Error: "invalid json body"})
		return
	}
	resp := s.hub.Profiles().RecordVoluntaryRewardedAd(claims.PlayerID, claims.Nickname, req)
	if resp.Ok && strings.EqualFold(strings.TrimSpace(req.Placement), "city_quick_repair") && strings.TrimSpace(req.TargetItemID) != "" {
		if ca, found := s.hub.Get(strings.TrimSpace(req.TargetItemID)); found {
			ext := ca.ApplyQuickRepair()
			resp.Message = fmt.Sprintf("%s（已扑灭 %d 处灾情并拨付 500 两应急修缮银）", resp.Message, ext)
		}
	}
	code := http.StatusOK
	if !resp.Ok {
		code = http.StatusBadRequest
	}
	writeJSON(w, code, resp)
}

func (s *Server) handleProfileGift(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	claims, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	var req domain.GiftCosmeticRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, domain.GiftCosmeticResponse{Ok: false, Error: "invalid json body"})
		return
	}
	resp := s.hub.Profiles().GiftCosmeticForPlatform(claims.PlayerID, claims.Nickname, claims.Platform, req)
	code := http.StatusOK
	if !resp.Ok {
		code = http.StatusBadRequest
	}
	writeJSON(w, code, resp)
}

func (s *Server) handleProfileRevokeGift(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	var req domain.RevokeGiftRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, domain.RevokeGiftResponse{Ok: false, Error: "invalid json body"})
		return
	}
	resp := s.hub.Profiles().RevokeGift(req)
	code := http.StatusOK
	if !resp.Ok {
		code = http.StatusBadRequest
	}
	writeJSON(w, code, resp)
}

func (s *Server) handleListCelebrations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	cityID := strings.TrimSpace(r.URL.Query().Get("cityId"))
	writeJSON(w, http.StatusOK, domain.ListCelebrationsResponse{
		Ok:     true,
		Events: s.hub.Workshop().ListCelebrations(cityID),
	})
}

func (s *Server) handleCastCelebration(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	claims, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	var req domain.CastCelebrationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, domain.CastCelebrationResponse{Ok: false, Error: "invalid json body"})
		return
	}
	resp := s.hub.Workshop().CastCelebration(claims.PlayerID, claims.Nickname, req)
	code := http.StatusOK
	if !resp.Ok {
		code = http.StatusBadRequest
	}
	writeJSON(w, code, resp)
}

func (s *Server) handleClaimCelebration(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	claims, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	var req domain.ClaimCelebrationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, domain.ClaimCelebrationResponse{Ok: false, Error: "invalid json body"})
		return
	}
	resp := s.hub.Workshop().ClaimCelebration(claims.PlayerID, claims.Nickname, req)
	code := http.StatusOK
	if !resp.Ok {
		code = http.StatusBadRequest
	}
	writeJSON(w, code, resp)
}

func (s *Server) handleWorkshopPuzzles(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		viewerID := ""
		if h := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(h, "Bearer ") {
			if c, err := s.tokens.Verify(strings.TrimPrefix(h, "Bearer ")); err == nil {
				viewerID = c.PlayerID
			}
		}
		code := strings.TrimSpace(r.URL.Query().Get("code"))
		list := s.hub.Workshop().ListPuzzles(viewerID, code)
		if code != "" && len(list) == 0 {
			writeJSON(w, http.StatusNotFound, domain.ListPuzzlesResponse{Ok: false, Error: "未找到该 6 位码对应的已发布城防考题"})
			return
		}
		writeJSON(w, http.StatusOK, domain.ListPuzzlesResponse{Ok: true, Puzzles: list})
	case http.MethodPost:
		claims, ok := s.requireAuth(w, r)
		if !ok {
			return
		}
		var req domain.CreatePuzzleRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, domain.CreatePuzzleResponse{Ok: false, Error: "invalid json body"})
			return
		}
		resp := s.hub.Workshop().CreatePuzzle(claims.PlayerID, claims.Nickname, req)
		status := http.StatusCreated
		if !resp.Ok {
			status = http.StatusBadRequest
		}
		writeJSON(w, status, resp)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
	}
}

func (s *Server) handleWorkshopLikePuzzle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	claims, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	var req domain.LikePuzzleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, domain.LikePuzzleResponse{Ok: false, Error: "invalid json body"})
		return
	}
	resp := s.hub.Workshop().LikePuzzle(claims.PlayerID, req.PuzzleID)
	code := http.StatusOK
	if !resp.Ok {
		code = http.StatusBadRequest
	}
	writeJSON(w, code, resp)
}

func (s *Server) handleSeasonCurrent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	writeJSON(w, http.StatusOK, domain.SeasonStatusResponse{
		Ok:                 true,
		ActiveSeason:       domain.ResolveActiveSeason(time.Now()),
		AllSeasonThemes:    domain.AllSeasonThemes(),
		FestivalTargetWins: domain.FestivalBeastTargetWins,
		FestivalBadgeID:    domain.FestivalBeastBadgeID,
		RolloverAdMaxPool:  domain.RolloverAdMaxPool,
		RolloverAdMaxWeeks: domain.RolloverAdMaxWeeks,
	})
}

func (s *Server) handleProfileSeasonRecall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	claims, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	var req domain.SetRecallBadgeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, domain.ProfileCommerceResponse{Ok: false, Error: "invalid json body"})
		return
	}
	resp := s.hub.Profiles().SetRecallTarget(claims.PlayerID, claims.Nickname, req.TargetSeasonID)
	code := http.StatusOK
	if !resp.Ok {
		code = http.StatusBadRequest
	}
	writeJSON(w, code, resp)
}

func (s *Server) handleDefenseSettle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	var req domain.DefenseSettleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, domain.DefenseSettleResponse{Ok: false, Error: "invalid json body"})
		return
	}
	canonical := fmt.Sprintf("%s|%s|%s|%t|%d|%d|%d", req.MatchID, req.CityID, req.Mode, req.Victory, req.WavesCleared, req.RewardSilver, req.RewardHonor)
	if strings.TrimSpace(req.PuzzleID) != "" {
		canonical = fmt.Sprintf("%s|%s|%t|%d", canonical, strings.TrimSpace(req.PuzzleID), req.IsPuzzleVerify, req.SpiritSpent)
	}
	if !s.tokens.VerifyMessage(canonical, req.Signature) {
		writeJSON(w, http.StatusUnauthorized, domain.DefenseSettleResponse{Ok: false, Error: "invalid settlement signature"})
		return
	}
	cityActor, ok := s.hub.Get(req.CityID)
	if !ok {
		writeJSON(w, http.StatusNotFound, domain.DefenseSettleResponse{Ok: false, Error: "city not found"})
		return
	}
	resp := cityActor.ApplyDefenseSettlement(req)
	if resp.Ok && !resp.Duplicate {
		if strings.TrimSpace(req.PuzzleID) != "" && req.Victory && s.hub.Workshop() != nil {
			clearerID := ""
			if len(req.ParticipantIDs) > 0 {
				clearerID = strings.TrimSpace(req.ParticipantIDs[0])
			}
			clearerName := clearerID
			if clearerID != "" && s.hub.Profiles() != nil {
				clearerName = s.hub.Profiles().GetProfile(clearerID, "").Nickname
			}
			s.hub.Workshop().RecordPuzzleClear(req.PuzzleID, clearerID, clearerName, req.IsPuzzleVerify, req.SpiritSpent)
		}
		if s.hub.Profiles() != nil {
			credited := make(map[string]bool)
			for _, pid := range req.ParticipantIDs {
				pid = strings.TrimSpace(pid)
				if pid == "" || pid == "system" || credited[pid] {
					continue
				}
				credited[pid] = true
				s.hub.Profiles().RecordBattleProgress(pid, "", req.Mode, req.Victory)
			}
			sum := cityActor.Summary()
			if sum.OwnerID != "" && sum.OwnerID != "system" && !credited[sum.OwnerID] {
				s.hub.Profiles().RecordBattleProgress(sum.OwnerID, sum.OwnerName, req.Mode, req.Victory)
			}
		}
	}
	log.Printf("city_node event=defense_settled city_id=%s mode=%s match_id=%s dup=%t silver=%d honor=%d",
		req.CityID, req.Mode, req.MatchID, resp.Duplicate, req.RewardSilver, req.RewardHonor)
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) requireAuth(w http.ResponseWriter, r *http.Request) (auth.Claims, bool) {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(h, "Bearer ") {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "missing bearer token"})
		return auth.Claims{}, false
	}
	claims, err := s.tokens.Verify(strings.TrimPrefix(h, "Bearer "))
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": err.Error()})
		return auth.Claims{}, false
	}
	return claims, true
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
