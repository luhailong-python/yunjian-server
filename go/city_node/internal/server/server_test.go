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

// 轻量 RFC 6455 测试客户端（纯标准库，用于端到端验证多人实时同步）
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
	if _, err := bw.WriteString(req); err != nil {
		t.Fatalf("write upgrade: %v", err)
	}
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
	hdr = append(hdr, 0x81) // FIN + text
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
	for i := 0; i < 12; i++ {
		env := c.readEnvelope(t)
		if env.Type == want {
			return env
		}
	}
	t.Fatalf("did not receive message type %q", want)
	return domain.WsEnvelope{}
}

func TestMultiplayerCitySyncAndPersistence(t *testing.T) {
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

	// 1. 验证 WebGL / 微信小游戏 CORS 预检
	optReq, _ := http.NewRequest(http.MethodOptions, ts.URL+"/api/v1/auth/login", nil)
	optResp, err := http.DefaultClient.Do(optReq)
	if err != nil || optResp.StatusCode != http.StatusNoContent {
		t.Fatalf("CORS preflight failed: status=%v err=%v", optResp, err)
	}
	if optResp.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("missing CORS header")
	}

	// 2. 两位城主分别登录（模拟 PC 与 微信小游戏 双端登录）
	login := func(acc, nick, plat string) domain.LoginResponse {
		body, _ := json.Marshal(domain.LoginRequest{Account: acc, Nickname: nick, Platform: plat})
		resp, err := http.Post(ts.URL+"/api/v1/auth/login", "application/json", bytes.NewReader(body))
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("login failed: %v", err)
		}
		defer resp.Body.Close()
		var out domain.LoginResponse
		_ = json.NewDecoder(resp.Body).Decode(&out)
		if !out.Ok || out.Token == "" {
			t.Fatalf("login response not ok: %+v", out)
		}
		return out
	}

	mayorA := login("mayor_a", "青云子", "pc")
	mayorB := login("mayor_b", "玄玉仙", "webgl_wx")

	// 3. Mayor A 创建一座新联机城池
	createBody, _ := json.Marshal(domain.CreateCityRequest{Name: "太清联机城", Width: 20, Height: 20})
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

	// 4. 两位城主通过 WebSocket 同时进入同一城池
	wsBase := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws/city"
	wsA := dialTestWS(t, wsBase+"?token="+url.QueryEscape(mayorA.Token)+"&cityId="+url.QueryEscape(cityID))
	defer wsA.conn.Close()
	snapEnvA := wsA.waitForType(t, "city_snapshot")
	var snapA domain.CitySnapshot
	_ = json.Unmarshal([]byte(snapEnvA.PayloadJSON), &snapA)
	if snapA.CityID != cityID || len(snapA.Buildings) == 0 {
		t.Fatalf("invalid initial snapshot: %+v", snapA)
	}

	wsB := dialTestWS(t, wsBase+"?token="+url.QueryEscape(mayorB.Token)+"&cityId="+url.QueryEscape(cityID))
	defer wsB.conn.Close()
	wsB.waitForType(t, "city_snapshot")

	// 5. Mayor A 在 (1, 1) 放置 3x3 府衙 xbld-d0 -> 验证 Mayor B 实时收到广播
	wsA.sendEnvelope(t, "place_building", cityID, domain.PlaceBuildingPayload{AssetID: "xbld-d0", X: 1, Y: 1, W: 3, H: 3})
	placedA := wsA.waitForType(t, "building_placed")
	placedB := wsB.waitForType(t, "building_placed")
	var bA, bB domain.BuildingInstance
	_ = json.Unmarshal([]byte(placedA.PayloadJSON), &bA)
	_ = json.Unmarshal([]byte(placedB.PayloadJSON), &bB)
	if bA.InstanceID == "" || bA.InstanceID != bB.InstanceID || bB.AssetID != "xbld-d0" {
		t.Fatalf("building broadcast mismatch: A=%+v B=%+v", bA, bB)
	}

	// 6. Mayor B 尝试在被 3x3 占用的 (2, 2) 重叠建造 -> 必须被服务端权威拒绝
	wsB.sendEnvelope(t, "place_building", cityID, domain.PlaceBuildingPayload{AssetID: "xbld-70", X: 2, Y: 2, W: 1, H: 1})
	errEnv := wsB.waitForType(t, "error")
	var errPayload domain.ErrorPayload
	_ = json.Unmarshal([]byte(errEnv.PayloadJSON), &errPayload)
	if errPayload.Code != "OCCUPIED" {
		t.Fatalf("expected OCCUPIED error, got %+v", errPayload)
	}

	// 7. Mayor A 发送聊天消息 -> Mayor B 实时收到
	wsA.sendEnvelope(t, "chat_send", cityID, domain.ChatPayload{Text: "道友，府衙建好了！"})
	chatB := wsB.waitForType(t, "chat_broadcast")
	var chatPayload domain.ChatPayload
	_ = json.Unmarshal([]byte(chatB.PayloadJSON), &chatPayload)
	if chatPayload.SenderName != "青云子" || chatPayload.Text != "道友，府衙建好了！" {
		t.Fatalf("unexpected chat broadcast: %+v", chatPayload)
	}

	// 8. Mayor B 拆除 (2, 2) 命中的 3x3 府衙 -> 双方收到 building_removed
	wsB.sendEnvelope(t, "bulldoze", cityID, domain.BulldozePayload{X: 2, Y: 2})
	remA := wsA.waitForType(t, "building_removed")
	var remPayload domain.BuildingRemovedPayload
	_ = json.Unmarshal([]byte(remA.PayloadJSON), &remPayload)
	if remPayload.InstanceID != bA.InstanceID {
		t.Fatalf("unexpected removed id: %+v", remPayload)
	}

	// 9. 验证重启后从磁盘持久化恢复城池
	hub.Shutdown()
	hub2, err := actor.NewCityHub(st, time.Hour)
	if err != nil {
		t.Fatalf("reload CityHub: %v", err)
	}
	defer hub2.Shutdown()
	if _, ok := hub2.Get(cityID); !ok {
		t.Fatalf("persisted city %s not found after restart", cityID)
	}
}
