package server

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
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
