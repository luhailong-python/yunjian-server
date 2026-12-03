package server

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"city_node/internal/actor"
	"city_node/internal/auth"
	"city_node/internal/domain"
	"city_node/internal/store"
)

type testWSClient struct {
	conn net.Conn
	br   *bufio.Reader
	bw   *bufio.Writer
}

func dialTestWS(t *testing.T, rawURL string) *testWSClient {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse ws url: %v", err)
	}
	c, err := net.DialTimeout("tcp", u.Host, 3*time.Second)
	if err != nil {
		t.Fatalf("dial tcp %s: %v", u.Host, err)
	}
	var keyBytes [16]byte
	_, _ = rand.Read(keyBytes[:])
	key := base64.StdEncoding.EncodeToString(keyBytes[:])

	br := bufio.NewReader(c)
	bw := bufio.NewWriter(c)
	req := "GET " + u.RequestURI() + " HTTP/1.1\r\n" +
		"Host: " + u.Host + "\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Key: " + key + "\r\n" +
		"Sec-WebSocket-Version: 13\r\n\r\n"
	_, _ = bw.WriteString(req)
	_ = bw.Flush()
	statusLine, err := br.ReadString('\n')
	if err != nil || !strings.Contains(statusLine, "101") {
		t.Fatalf("unexpected upgrade status: %q err=%v", statusLine, err)
	}
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			t.Fatalf("read header: %v", err)
		}
		if line == "\r\n" {
			break
		}
	}
	return &testWSClient{conn: c, br: br, bw: bw}
}

func (c *testWSClient) sendEnvelope(t *testing.T, msgType, cityID string, payload any) {
	t.Helper()
	p, _ := json.Marshal(payload)
	raw, _ := json.Marshal(domain.WsEnvelope{
		Type:        msgType,
		Seq:         1,
		CityID:      cityID,
		PayloadJSON: string(p),
	})
	var mask [4]byte
	_, _ = rand.Read(mask[:])
	n := len(raw)
	var hdr []byte
	hdr = append(hdr, 0x81)
	if n <= 125 {
		hdr = append(hdr, 0x80|byte(n))
	} else {
		hdr = append(hdr, 0x80|126, byte(n>>8), byte(n))
	}
	hdr = append(hdr, mask[:]...)
	masked := make([]byte, n)
	for i := range raw {
		masked[i] = raw[i] ^ mask[i%4]
	}
	_, _ = c.bw.Write(hdr)
	_, _ = c.bw.Write(masked)
	_ = c.bw.Flush()
}

func (c *testWSClient) readEnvelope(t *testing.T) domain.WsEnvelope {
	t.Helper()
	_ = c.conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var hdr [2]byte
	if _, err := io.ReadFull(c.br, hdr[:]); err != nil {
		t.Fatalf("read ws header: %v", err)
	}
	length := uint64(hdr[1] & 0x7F)
	if length == 126 {
		var ext [2]byte
		_, _ = io.ReadFull(c.br, ext[:])
		length = uint64(binary.BigEndian.Uint16(ext[:]))
	} else if length == 127 {
		var ext [8]byte
		_, _ = io.ReadFull(c.br, ext[:])
		length = binary.BigEndian.Uint64(ext[:])
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(c.br, payload); err != nil {
		t.Fatalf("read ws payload: %v", err)
	}
	var env domain.WsEnvelope
	if err := json.Unmarshal(payload, &env); err != nil {
		t.Fatalf("unmarshal ws envelope: %v", err)
	}
	return env
}

func (c *testWSClient) waitForType(t *testing.T, want string) domain.WsEnvelope {
	t.Helper()
	for i := 0; i < 20; i++ {
		env := c.readEnvelope(t)
		if env.Type == want {
			return env
		}
	}
	t.Fatalf("did not receive message type %q", want)
	return domain.WsEnvelope{}
}

func TestMultiplayerCitySimulationEndToEnd(t *testing.T) {
	dataDir := t.TempDir()
	st, err := store.NewFileStore(dataDir)
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	hub, err := actor.NewCityHub(st, time.Hour)
	if err != nil {
		t.Fatalf("NewCityHub: %v", err)
	}
	defer hub.Shutdown()

	tokens := auth.NewTokenManager("test-secret", time.Hour)
	srv := NewServer("test-node", "", tokens, hub)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. CORS 预检验证（WebGL / 微信小游戏必需）
	optReq, _ := http.NewRequest(http.MethodOptions, ts.URL+"/api/v1/auth/login", nil)
	optResp, err := http.DefaultClient.Do(optReq)
	if err != nil || optResp.StatusCode != http.StatusNoContent || optResp.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("CORS preflight failed")
	}

	login := func(acc, nick, plat string) domain.LoginResponse {
		body, _ := json.Marshal(domain.LoginRequest{Account: acc, Nickname: nick, Platform: plat})
		resp, err := http.Post(ts.URL+"/api/v1/auth/login", "application/json", bytes.NewReader(body))
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("login failed: %v", err)
		}
		defer resp.Body.Close()
		var out domain.LoginResponse
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return out
	}

	mayorA := login("mayor_a", "青云子", "pc")
	mayorB := login("mayor_b", "玄玉仙", "webgl_wx")

	createBody, _ := json.Marshal(domain.CreateCityRequest{Name: "太清联机城", Width: 24, Height: 24})
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/cities", bytes.NewReader(createBody))
	req.Header.Set("Authorization", "Bearer "+mayorA.Token)
	cResp, err := http.DefaultClient.Do(req)
	if err != nil || cResp.StatusCode != http.StatusCreated {
		t.Fatalf("create city failed: %v", err)
	}
	var created domain.CreateCityResponse
	_ = json.NewDecoder(cResp.Body).Decode(&created)
	cResp.Body.Close()
	cityID := created.City.CityID

	wsBase := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws/city"
	wsA := dialTestWS(t, wsBase+"?token="+url.QueryEscape(mayorA.Token)+"&cityId="+url.QueryEscape(cityID))
	defer wsA.conn.Close()
	snapEnv := wsA.waitForType(t, "city_snapshot")
	var snap domain.CitySnapshot
	_ = json.Unmarshal([]byte(snapEnv.PayloadJSON), &snap)

	// 验证初始十字路口已自动拼接为 xbld-2b，且初始地下供水管已连通
	foundCrossroads := false
	for _, b := range snap.Buildings {
		if b.X == 10 && b.Y == 10 && b.AssetID == "xbld-2b" {
			foundCrossroads = true
		}
	}
	if !foundCrossroads {
		t.Fatalf("expected starter road at (10,10) to auto-tile into crossroads xbld-2b")
	}
	if snap.Stats.WateredTileCount == 0 {
		t.Fatalf("expected starter underground pipes to serve watered tiles")
	}

	wsB := dialTestWS(t, wsBase+"?token="+url.QueryEscape(mayorB.Token)+"&cityId="+url.QueryEscape(cityID))
	defer wsB.conn.Close()
	wsB.waitForType(t, "city_snapshot")

	// 开启开放共建以便演示双人协同铺管建城（默认访客拦截逻辑在 TestRegionWorldPermissionsTradeAidAndDefenseSettle 专项验证）
	wsA.sendEnvelope(t, "set_open_build", cityID, domain.SetOpenBuildPayload{OpenBuild: true})
	wsB.waitForType(t, "roster_updated")

	// 2. 路网四方向自动拼接验证：在 (3,3) 周围造四条路后，再造中心路，应自动识别为十字路口 xbld-2b
	for _, pt := range [][2]int{{2, 3}, {4, 3}, {3, 2}, {3, 4}} {
		wsA.sendEnvelope(t, "place_building", cityID, domain.PlaceBuildingPayload{AssetID: "xbld-1d", X: pt[0], Y: pt[1], W: 1, H: 1})
		wsA.waitForType(t, "building_placed")
		wsB.waitForType(t, "building_placed")
	}
	wsA.sendEnvelope(t, "place_building", cityID, domain.PlaceBuildingPayload{AssetID: "xbld-1d", X: 3, Y: 3, W: 1, H: 1})
	placedCenter := wsA.waitForType(t, "building_placed")
	var roadCenter domain.BuildingInstance
	_ = json.Unmarshal([]byte(placedCenter.PayloadJSON), &roadCenter)
	if roadCenter.AssetID != "xbld-2b" {
		t.Fatalf("expected auto-tiled crossroads xbld-2b at (3,3), got %s", roadCenter.AssetID)
	}
	wsB.waitForType(t, "building_placed")

	// 3. 地下供水管铺设 + 自动拼接 + 通水 BFS 验证
	wsB.sendEnvelope(t, "place_underground", cityID, domain.PlaceUndergroundPayload{Kind: "pipe", X: 6, Y: 9})
	uEnv := wsA.waitForType(t, "underground_updated")
	var uUp domain.UndergroundUpdatedPayload
	_ = json.Unmarshal([]byte(uEnv.PayloadJSON), &uUp)
	if len(uUp.Updated) == 0 || !uUp.Updated[0].Watered {
		t.Fatalf("expected new pipe connected to main pipe to be watered: %+v", uUp)
	}
	wsB.waitForType(t, "underground_updated")

	// 4. 分区规划 + RCI 模拟 Tick 自然成长出真实建筑
	wsA.sendEnvelope(t, "place_zone", cityID, domain.PlaceZonePayload{ZoneID: "zone-residential-dense", X: 5, Y: 11})
	wsA.waitForType(t, "zone_updated")
	wsB.waitForType(t, "zone_updated")

	cityActor, _ := hub.Get(cityID)
	cityActor.ForceTick()
	grownEnv := wsB.waitForType(t, "building_placed")
	var grownBld domain.BuildingInstance
	_ = json.Unmarshal([]byte(grownEnv.PayloadJSON), &grownBld)
	if grownBld.OwnerID != "zone_growth" {
		t.Fatalf("expected organic zone growth building, got %+v", grownBld)
	}

	// 5. 预算调整 + 发行债券 + 新闻事件验证
	wsA.sendEnvelope(t, "set_budget", cityID, domain.SetBudgetPayload{
		TaxResidential: 9, TaxCommercial: 8, TaxIndustrial: 7,
		FundingServices: 90, FundingTransport: 100, BondAction: "issue",
	})
	newsEnv := wsB.waitForType(t, "news_event")
	var news domain.NewsEvent
	_ = json.Unmarshal([]byte(newsEnv.PayloadJSON), &news)
	if news.IllustrationID == "" || news.Headline == "" {
		t.Fatalf("expected illustrated bond news event, got %+v", news)
	}

	// 6. 灾害触发 + 紧急救灾扑灭验证
	wsA.sendEnvelope(t, "trigger_disaster", cityID, domain.TriggerDisasterPayload{Kind: "fire", X: 10, Y: 10})
	disEnv := wsB.waitForType(t, "disasters_updated")
	var disUp domain.DisastersUpdatedPayload
	_ = json.Unmarshal([]byte(disEnv.PayloadJSON), &disUp)
	if len(disUp.Disasters) == 0 {
		t.Fatalf("expected active fire disaster")
	}
	wsB.sendEnvelope(t, "dispatch_emergency", cityID, domain.DispatchEmergencyPayload{X: 10, Y: 10})
	disClearedEnv := wsB.waitForType(t, "disasters_updated")
	var disCleared domain.DisastersUpdatedPayload
	_ = json.Unmarshal([]byte(disClearedEnv.PayloadJSON), &disCleared)
	if len(disCleared.Disasters) != 0 {
		t.Fatalf("expected fire to be extinguished by emergency dispatch, got %+v", disCleared.Disasters)
	}

	// 7. 地形编辑验证
	wsA.sendEnvelope(t, "edit_terrain", cityID, domain.EditTerrainPayload{Action: "raise", X: 0, Y: 0})
	terEnv := wsB.waitForType(t, "terrain_updated")
	var terUp domain.TerrainUpdatedPayload
	_ = json.Unmarshal([]byte(terEnv.PayloadJSON), &terUp)
	if terUp.Tile.Elevation != 1 {
		t.Fatalf("expected elevation 1 at (0,0), got %+v", terUp.Tile)
	}

	// 8. 持久化重启恢复验证
	wsA.conn.Close()
	wsB.conn.Close()
	hub.Shutdown()

	hub2, err := actor.NewCityHub(st, time.Hour)
	if err != nil {
		t.Fatalf("reload CityHub: %v", err)
	}
	defer hub2.Shutdown()
	reloaded, ok := hub2.Get(cityID)
	if !ok {
		t.Fatalf("city %s missing after restart", cityID)
	}
	if reloaded.Snapshot().Stats.Budget.BondDebt != 10000 {
		t.Fatalf("expected persisted bond debt 10000, got %d", reloaded.Snapshot().Stats.Budget.BondDebt)
	}
}

func TestRegionWorldPermissionsTradeAidAndDefenseSettle(t *testing.T) {
	st, err := store.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	hub, err := actor.NewCityHub(st, time.Hour)
	if err != nil {
		t.Fatalf("NewCityHub: %v", err)
	}
	defer hub.Shutdown()

	tokens := auth.NewTokenManager("test-secret", time.Hour)
	srv := NewServer("test-city-node", "", tokens, hub)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	httpPost := func(path, bearer string, body any, out any) int {
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest(http.MethodPost, ts.URL+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		defer resp.Body.Close()
		if out != nil {
			_ = json.NewDecoder(resp.Body).Decode(out)
		}
		return resp.StatusCode
	}

	var loginA, loginB domain.LoginResponse
	httpPost("/api/v1/auth/login", "", domain.LoginRequest{Account: "ownerA", Nickname: "孙权城主", Platform: "pc", AvatarID: "avatar_01"}, &loginA)
	httpPost("/api/v1/auth/login", "", domain.LoginRequest{Account: "guestB", Nickname: "诸葛访客", Platform: "webgl_wx", AvatarID: "avatar_03"}, &loginB)
	if !loginA.Ok || !loginB.Ok || loginA.AvatarID != "avatar_01" || loginB.AvatarID != "avatar_03" {
		t.Fatalf("unexpected login responses: %+v %+v", loginA, loginB)
	}

	var cityA, cityB domain.CreateCityResponse
	httpPost("/api/v1/cities", loginA.Token, domain.CreateCityRequest{Name: "建业仙城", Width: 24, Height: 24}, &cityA)
	httpPost("/api/v1/cities", loginB.Token, domain.CreateCityRequest{Name: "卧龙仙城", Width: 24, Height: 24}, &cityB)
	if !cityA.Ok || !cityB.Ok {
		t.Fatalf("create cities failed: %+v %+v", cityA, cityB)
	}

	// 1. 访客防拆权限验证：guestB 默认进入建业仙城为 visitor，拆除/建造应被拒
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws/city"
	wsA := dialTestWS(t, wsURL+"?token="+url.QueryEscape(loginA.Token)+"&cityId="+url.QueryEscape(cityA.City.CityID))
	defer wsA.conn.Close()
	wsA.waitForType(t, "city_snapshot")

	wsB := dialTestWS(t, wsURL+"?token="+url.QueryEscape(loginB.Token)+"&cityId="+url.QueryEscape(cityA.City.CityID))
	defer wsB.conn.Close()
	wsB.waitForType(t, "city_snapshot")

	wsB.sendEnvelope(t, "bulldoze", cityA.City.CityID, domain.BulldozePayload{X: 10, Y: 10})
	errEnv := wsB.waitForType(t, "error")
	var ep domain.ErrorPayload
	_ = json.Unmarshal([]byte(errEnv.PayloadJSON), &ep)
	if ep.Code != "FORBIDDEN_VISITOR" {
		t.Fatalf("expected FORBIDDEN_VISITOR when visitor bulldozes, got %+v", ep)
	}

	// 主城主授权 guestB 为 builder 后即可建造
	wsA.sendEnvelope(t, "set_member_role", cityA.City.CityID, domain.SetMemberRolePayload{TargetPlayerID: loginB.PlayerID, Role: "builder"})
	wsB.waitForType(t, "roster_updated")
	wsB.sendEnvelope(t, "place_building", cityA.City.CityID, domain.PlaceBuildingPayload{AssetID: "xbld-06", X: 2, Y: 2, W: 1, H: 1})
	wsA.waitForType(t, "building_placed")

	// 2. 光标联机广播验证
	wsB.sendEnvelope(t, "cursor_move", cityA.City.CityID, domain.CursorMovePayload{X: 7, Y: 8})
	curEnv := wsA.waitForType(t, "cursor_moved")
	var cur domain.CursorMovePayload
	_ = json.Unmarshal([]byte(curEnv.PayloadJSON), &cur)
	if cur.X != 7 || cur.Y != 8 || cur.AvatarID != "avatar_03" {
		t.Fatalf("unexpected cursor_moved payload: %+v", cur)
	}

	// 3. 跨城商贸挂单托管 & 成交验证
	var createOrd domain.TradeOrderResponse
	httpPost("/api/v1/world/orders", loginA.Token, domain.CreateTradeOrderRequest{
		SellerCityID: cityA.City.CityID,
		ResourceType: "power",
		Amount:       100,
		PriceSilver:  1200,
	}, &createOrd)
	if !createOrd.Ok || createOrd.Order == nil {
		t.Fatalf("create trade order failed: %+v", createOrd)
	}
	var acceptOrd domain.TradeOrderResponse
	httpPost("/api/v1/world/orders/accept", loginB.Token, domain.AcceptTradeOrderRequest{
		OrderID:     createOrd.Order.OrderID,
		BuyerCityID: cityB.City.CityID,
	}, &acceptOrd)
	if !acceptOrd.Ok || acceptOrd.Order.Status != "filled" {
		t.Fatalf("accept trade order failed: %+v", acceptOrd)
	}

	// 4. 邻城灾情驰援验证
	wsA.sendEnvelope(t, "trigger_disaster", cityA.City.CityID, domain.TriggerDisasterPayload{Kind: "fire", X: 9, Y: 9})
	wsA.waitForType(t, "disasters_updated")
	var aidResp domain.NeighborAidResponse
	httpPost("/api/v1/world/aid", loginB.Token, domain.NeighborAidRequest{
		FromCityID:   cityB.City.CityID,
		TargetCityID: cityA.City.CityID,
		SilverGift:   1000,
	}, &aidResp)
	if !aidResp.Ok || aidResp.ExtinguishedCount != 1 || aidResp.HonorGranted <= 0 {
		t.Fatalf("neighbor aid failed: %+v", aidResp)
	}

	// 5. 独立战斗服 HMAC 幂等结算验证（含非法签名拒绝 + 重复提交去重）
	settleReq := domain.DefenseSettleRequest{
		MatchID:      "match_coop_001",
		CityID:       cityA.City.CityID,
		Mode:         "coop_wave",
		Victory:      true,
		WavesCleared: 5,
		RewardSilver: 4500,
		RewardHonor:  120,
		Headline:     "建业仙城护城大阵大捷",
		Signature:    "forged-bad-sig",
	}
	var badResp domain.DefenseSettleResponse
	if code := httpPost("/api/v1/internal/defense-settle", "", settleReq, &badResp); code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for forged signature, got %d", code)
	}
	canonical := fmt.Sprintf("%s|%s|%s|%t|%d|%d|%d", settleReq.MatchID, settleReq.CityID, settleReq.Mode, settleReq.Victory, settleReq.WavesCleared, settleReq.RewardSilver, settleReq.RewardHonor)
	settleReq.Signature = tokens.SignMessage(canonical)
	var okResp1, okResp2 domain.DefenseSettleResponse
	httpPost("/api/v1/internal/defense-settle", "", settleReq, &okResp1)
	if !okResp1.Ok || okResp1.Duplicate || okResp1.NewHonor < 120 {
		t.Fatalf("first valid settlement failed: %+v", okResp1)
	}
	httpPost("/api/v1/internal/defense-settle", "", settleReq, &okResp2)
	if !okResp2.Ok || !okResp2.Duplicate || okResp2.NewBalance != okResp1.NewBalance {
		t.Fatalf("expected idempotent duplicate settlement, got %+v vs %+v", okResp2, okResp1)
	}

	// 6. 大区地图与繁荣排行验证
	resp, err := http.Get(ts.URL + "/api/v1/world/region")
	if err != nil {
		t.Fatalf("GET /api/v1/world/region: %v", err)
	}
	defer resp.Body.Close()
	var world domain.RegionWorldResponse
	_ = json.NewDecoder(resp.Body).Decode(&world)
	if !world.Ok || len(world.Cities) < 3 || len(world.Rankings) < 3 {
		t.Fatalf("unexpected region world snapshot: %+v", world)
	}
}

func TestFairCommerceSynergyMilestonesAndNeighborCharm(t *testing.T) {
	st, err := store.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	hub, err := actor.NewCityHub(st, 5*time.Second)
	if err != nil {
		t.Fatalf("NewCityHub: %v", err)
	}
	defer hub.Shutdown()

	tokens := auth.NewTokenManager("fair-commerce-secret", time.Hour)
	srv := NewServer("test-node-fair", "", tokens, hub)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	httpReq := func(method, path, bearer string, body any, out any) int {
		var rdr *bytes.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		} else {
			rdr = bytes.NewReader(nil)
		}
		req, _ := http.NewRequest(method, ts.URL+path, rdr)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer resp.Body.Close()
		if out != nil {
			_ = json.NewDecoder(resp.Body).Decode(out)
		}
		return resp.StatusCode
	}

	var loginA, loginB domain.LoginResponse
	httpReq(http.MethodPost, "/api/v1/auth/login", "", domain.LoginRequest{Account: "fairA", Nickname: "清风城主", Platform: "wx_minigame"}, &loginA)
	httpReq(http.MethodPost, "/api/v1/auth/login", "", domain.LoginRequest{Account: "fairB", Nickname: "明月城主", Platform: "steam"}, &loginB)
	if !loginA.Ok || !loginB.Ok {
		t.Fatalf("login failed")
	}

	var cityA, cityB domain.CreateCityResponse
	httpReq(http.MethodPost, "/api/v1/cities", loginA.Token, domain.CreateCityRequest{Name: "清风仙城", Width: 24, Height: 24}, &cityA)
	httpReq(http.MethodPost, "/api/v1/cities", loginB.Token, domain.CreateCityRequest{Name: "明月仙城", Width: 24, Height: 24}, &cityB)

	// 1. 核验良心商业化红线：0 数值付费、永不过期通行证、绝无强制插屏广告
	var comm domain.ProfileCommerceResponse
	httpReq(http.MethodGet, "/api/v1/profile/commerce", loginA.Token, nil, &comm)
	if !comm.Ok || !comm.ZeroPayToWinGuaranteed || !comm.NeverExpiresPass || !comm.NoForcedInterstitialAds || comm.Profile == nil {
		t.Fatalf("unexpected commerce policy: %+v", comm)
	}
	for _, it := range comm.Catalog {
		if !it.ZeroPayToWin || it.CombatBonus != 0 {
			t.Fatalf("catalog item violates ZeroPayToWin / combatBonus==0: %+v", it)
		}
	}
	if comm.Profile.TotalCombatBonus != 0 {
		t.Fatalf("expected profile totalCombatBonus==0, got %d", comm.Profile.TotalCombatBonus)
	}

	// 2. 串门贴招财符轻互动 + 推进游历经验与一次性里程碑
	var charmResp domain.NeighborCharmResponse
	httpReq(http.MethodPost, "/api/v1/world/charm", loginA.Token, domain.NeighborCharmRequest{
		FromCityID:   cityA.City.CityID,
		TargetCityID: cityB.City.CityID,
		Greeting:     "新春招财纳福！",
	}, &charmResp)
	if !charmResp.Ok || charmResp.HonorGranted <= 0 || charmResp.JourneyXpGranted <= 0 {
		t.Fatalf("neighbor charm failed: %+v", charmResp)
	}
	// 再贴一次累计游历经验达 60 (>= 50 可领 1 阶永不过期游历奖励)
	httpReq(http.MethodPost, "/api/v1/world/charm", loginA.Token, domain.NeighborCharmRequest{
		FromCityID:   cityA.City.CityID,
		TargetCityID: cityB.City.CityID,
		Greeting:     "再送招财符！",
	}, &charmResp)

	// 3. 免费用福禄纪念币解锁纯外观称号并装备
	var unlockTitle domain.ProfileCommerceResponse
	httpReq(http.MethodPost, "/api/v1/profile/unlock", loginA.Token, domain.UnlockCommerceItemRequest{
		ItemID: "title_cloud_mayor",
		Source: "cosmetic_coins",
	}, &unlockTitle)
	if !unlockTitle.Ok {
		t.Fatalf("unlock pure cosmetic title failed: %+v", unlockTitle)
	}
	var equipResp domain.ProfileCommerceResponse
	httpReq(http.MethodPost, "/api/v1/profile/equip", loginA.Token, domain.EquipCosmeticRequest{
		Category: "title",
		ItemID:   "title_cloud_mayor",
	}, &equipResp)
	if !equipResp.Ok || equipResp.Profile.EquippedTitle != "title_cloud_mayor" {
		t.Fatalf("equip title failed: %+v", equipResp)
	}

	// 4. 购买永久免广告特权卡 + 永不过期游历通行证，核验激励视频接口自动免广告直通
	var unlockAdFree domain.ProfileCommerceResponse
	httpReq(http.MethodPost, "/api/v1/profile/unlock", loginA.Token, domain.UnlockCommerceItemRequest{
		ItemID: "entitlement_ad_free_forever",
		Source: "store_direct",
	}, &unlockAdFree)
	if !unlockAdFree.Ok || !unlockAdFree.Profile.AdFreeForever {
		t.Fatalf("unlock ad-free card failed: %+v", unlockAdFree)
	}
	var adResp domain.VoluntaryRewardedAdResponse
	httpReq(http.MethodPost, "/api/v1/profile/rewarded-ad", loginA.Token, domain.VoluntaryRewardedAdRequest{
		Placement: "cosmetic_coin_bonus",
	}, &adResp)
	if !adResp.Ok || !adResp.SkippedByAdFreeCard || adResp.GrantedCosmeticCoins != 40 {
		t.Fatalf("expected ad-free card to skip voluntary rewarded ad, got %+v", adResp)
	}

	var unlockPass domain.ProfileCommerceResponse
	httpReq(http.MethodPost, "/api/v1/profile/unlock", loginA.Token, domain.UnlockCommerceItemRequest{
		ItemID: "pass_evergreen_journey",
		Source: "store_direct",
	}, &unlockPass)
	if !unlockPass.Ok || !unlockPass.Profile.JourneyPassOwned {
		t.Fatalf("unlock journey pass failed: %+v", unlockPass)
	}
	var claimFree, claimPass domain.ProfileCommerceResponse
	httpReq(http.MethodPost, "/api/v1/profile/journey/claim", loginA.Token, domain.ClaimJourneyTierRequest{Tier: 1, Track: "free"}, &claimFree)
	httpReq(http.MethodPost, "/api/v1/profile/journey/claim", loginA.Token, domain.ClaimJourneyTierRequest{Tier: 1, Track: "pass"}, &claimPass)
	if !claimFree.Ok || !claimPass.Ok {
		t.Fatalf("claim evergreen journey tier 1 failed: free=%+v pass=%+v", claimFree, claimPass)
	}
	// 防重复领取
	var dupClaim domain.ProfileCommerceResponse
	if code := httpReq(http.MethodPost, "/api/v1/profile/journey/claim", loginA.Token, domain.ClaimJourneyTierRequest{Tier: 1, Track: "free"}, &dupClaim); code != http.StatusBadRequest {
		t.Fatalf("expected 400 on duplicate journey tier claim, got %d", code)
	}

	// 5. 核验城建->守城词条联动、里程碑进度与守城胜场解锁奇观图纸
	settleReq := domain.DefenseSettleRequest{
		MatchID:      "match_fair_001",
		CityID:       cityA.City.CityID,
		Mode:         "coop_wave",
		Victory:      true,
		WavesCleared: 5,
		RewardSilver: 3600,
		RewardHonor:  100,
		Headline:     "清风仙城守城凯旋",
	}
	canonical := fmt.Sprintf("%s|%s|%s|%t|%d|%d|%d", settleReq.MatchID, settleReq.CityID, settleReq.Mode, settleReq.Victory, settleReq.WavesCleared, settleReq.RewardSilver, settleReq.RewardHonor)
	settleReq.Signature = tokens.SignMessage(canonical)
	var sResp domain.DefenseSettleResponse
	httpReq(http.MethodPost, "/api/v1/internal/defense-settle", "", settleReq, &sResp)
	if !sResp.Ok {
		t.Fatalf("defense settle failed: %+v", sResp)
	}

	var snap domain.CitySnapshot
	httpReq(http.MethodGet, "/api/v1/cities/"+cityA.City.CityID, "", nil, &snap)
	if snap.DefenseSynergy.ThunderHastePct <= 0 || snap.DefenseSynergy.WaterSlowPct <= 0 || snap.DefenseSynergy.StartSpiritBonus <= 0 {
		t.Fatalf("expected positive city->defense synergy, got %+v", snap.DefenseSynergy)
	}
	if len(snap.UnlockedLandmarks) == 0 || !snap.HasDefenseVictory || !snap.HasSocialAction {
		t.Fatalf("expected unlocked landmark & milestones flags, got landmarks=%v defense=%t social=%t",
			snap.UnlockedLandmarks, snap.HasDefenseVictory, snap.HasSocialAction)
	}
	var snapB domain.CitySnapshot
	httpReq(http.MethodGet, "/api/v1/cities/"+cityB.City.CityID, "", nil, &snapB)
	if snapB.CharmCount != 2 {
		t.Fatalf("expected target city charmCount=2, got %d", snapB.CharmCount)
	}

	// 6. 验证组合包折扣解锁 + 新纯外观槽位装备 + 好友外观赠礼 + 联机快捷表情广播
	var bundleResp domain.ProfileCommerceResponse
	httpReq(http.MethodPost, "/api/v1/profile/unlock", loginA.Token, domain.UnlockCommerceItemRequest{
		ItemID: "bundle_spring_full",
		Source: "store_direct",
	}, &bundleResp)
	if !bundleResp.Ok || bundleResp.Profile.TotalCombatBonus != 0 {
		t.Fatalf("unlock discounted cosmetic bundle failed: %+v", bundleResp)
	}
	var eqMvp domain.ProfileCommerceResponse
	httpReq(http.MethodPost, "/api/v1/profile/equip", loginA.Token, domain.EquipCosmeticRequest{
		Category: "mvp_action",
		ItemID:   "mvp_spring_salute",
	}, &eqMvp)
	if !eqMvp.Ok || eqMvp.Profile.EquippedMvpAction != "mvp_spring_salute" || eqMvp.Profile.TotalCombatBonus != 0 {
		t.Fatalf("equip mvp_action failed: %+v", eqMvp)
	}

	var giftResp domain.GiftCosmeticResponse
	httpReq(http.MethodPost, "/api/v1/profile/gift", loginA.Token, domain.GiftCosmeticRequest{
		TargetPlayerID: loginB.PlayerID,
		TargetNickname: loginB.Nickname,
		ItemID:         "emote_taoist_fest",
		Message:        "新春开黑同乐！",
	}, &giftResp)
	if !giftResp.Ok || giftResp.CombatBonus != 0 {
		t.Fatalf("gift cosmetic failed: %+v", giftResp)
	}
	var commB domain.ProfileCommerceResponse
	httpReq(http.MethodGet, "/api/v1/profile/commerce", loginB.Token, nil, &commB)
	if !commB.Ok || len(commB.Profile.GiftsReceived) != 1 || commB.Profile.TotalCombatBonus != 0 {
		t.Fatalf("expected friend B to receive pure cosmetic gift, got %+v", commB.Profile)
	}

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws/city"
	wsA := dialTestWS(t, wsURL+"?token="+url.QueryEscape(loginA.Token)+"&cityId="+url.QueryEscape(cityA.City.CityID))
	defer wsA.conn.Close()
	wsA.waitForType(t, "city_snapshot")
	wsA.sendEnvelope(t, "send_emote", cityA.City.CityID, domain.QuickEmotePayload{EmoteID: "fortune"})
	emEnv := wsA.waitForType(t, "emote_broadcast")
	var em domain.QuickEmotePayload
	_ = json.Unmarshal([]byte(emEnv.PayloadJSON), &em)
	if em.EmoteID != "fortune" || em.Label == "" {
		t.Fatalf("unexpected emote broadcast: %+v", em)
	}
}
