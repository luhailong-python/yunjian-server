package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"city_node/internal/actor"
	"city_node/internal/auth"
	"city_node/internal/domain"
	"city_node/internal/store"
)

func TestSecurityLimitsRevokeAuthUnlockSourceAndPuzzleAuthorOnly(t *testing.T) {
	st, err := store.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	hub, err := actor.NewCityHub(st, time.Hour)
	if err != nil {
		t.Fatalf("NewCityHub: %v", err)
	}
	defer hub.Shutdown()

	tokens := auth.NewTokenManager("audit-sec-secret", time.Hour)
	srv := NewServer("audit-city-1", "", tokens, hub)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	postJSON := func(path, bearer string, raw []byte, out any) int {
		req, _ := http.NewRequest(http.MethodPost, ts.URL+path, bytes.NewReader(raw))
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

	// 1. 超过 1 MiB 的超大 JSON 请求必须被拦截（413）
	oversize := []byte(`{"account":"` + strings.Repeat("a", (1<<20)+128) + `","nickname":"x","platform":"pc"}`)
	if code := postJSON("/api/v1/auth/login", "", oversize, nil); code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversize body, got %d", code)
	}

	var loginA, loginB domain.LoginResponse
	bA, _ := json.Marshal(domain.LoginRequest{Account: "secA", Nickname: "甲城主", Platform: "pc"})
	bB, _ := json.Marshal(domain.LoginRequest{Account: "secB", Nickname: "乙城主", Platform: "pc"})
	postJSON("/api/v1/auth/login", "", bA, &loginA)
	postJSON("/api/v1/auth/login", "", bB, &loginB)
	if !loginA.Ok || !loginB.Ok {
		t.Fatalf("login failed")
	}

	// 2. 拒绝伪造或未知解锁来源
	badUnlock, _ := json.Marshal(domain.UnlockCommerceItemRequest{
		ItemID: "theme_spring_festival",
		Source: "spoofed_free_gateway",
	})
	var badResp domain.ProfileCommerceResponse
	if code := postJSON("/api/v1/profile/unlock", loginA.Token, badUnlock, &badResp); code != http.StatusBadRequest || badResp.Ok {
		t.Fatalf("expected 400 rejecting unknown unlock source, got code=%d resp=%+v", code, badResp)
	}

	// 3. 第三方无权恶意撤销他人赠礼，仅原赠礼人可撤回
	giftReq, _ := json.Marshal(domain.GiftCosmeticRequest{
		TargetPlayerID: loginB.PlayerID,
		TargetNickname: loginB.Nickname,
		ItemID:         "title_cloud_mayor",
	})
	var giftResp domain.GiftCosmeticResponse
	if code := postJSON("/api/v1/profile/gift", loginA.Token, giftReq, &giftResp); code != http.StatusOK || !giftResp.Ok {
		t.Fatalf("gift failed: code=%d resp=%+v", code, giftResp)
	}
	revokeReq, _ := json.Marshal(domain.RevokeGiftRequest{
		TargetPlayerID: loginB.PlayerID,
		GiftID:         giftResp.GiftID,
		Reason:         "test",
	})
	var thirdRev domain.RevokeGiftResponse
	if code := postJSON("/api/v1/profile/gift/revoke", loginB.Token, revokeReq, &thirdRev); code != http.StatusBadRequest || thirdRev.Ok {
		t.Fatalf("expected recipient B blocked from revoking sender A gift, got code=%d resp=%+v", code, thirdRev)
	}
	var senderRev domain.RevokeGiftResponse
	if code := postJSON("/api/v1/profile/gift/revoke", loginA.Token, revokeReq, &senderRev); code != http.StatusOK || !senderRev.Ok {
		t.Fatalf("expected sender A allowed to revoke gift, got code=%d resp=%+v", code, senderRev)
	}

	// 4. 草稿考题不可因非作者的 isPuzzleVerify 标志被绕过转正，仅作者通关转正
	var cityResp domain.CreateCityResponse
	cityRaw, _ := json.Marshal(domain.CreateCityRequest{Name: "考题验真城", Width: 24, Height: 24})
	if code := postJSON("/api/v1/cities", loginA.Token, cityRaw, &cityResp); code != http.StatusOK && code != http.StatusCreated {
		t.Fatalf("create city failed: code=%d resp=%+v", code, cityResp)
	}
	puzReqRaw, _ := json.Marshal(domain.CreatePuzzleRequest{
		CityID: cityResp.City.CityID,
		Title:  "九霄守阵试炼",
	})
	var puzResp domain.CreatePuzzleResponse
	if code := postJSON("/api/v1/workshop/puzzles", loginA.Token, puzReqRaw, &puzResp); code != http.StatusCreated || !puzResp.Ok {
		t.Fatalf("create puzzle failed: code=%d resp=%+v", code, puzResp)
	}
	settleByB := domain.DefenseSettleRequest{
		MatchID:        "m_forged_verify",
		CityID:         cityResp.City.CityID,
		Mode:           "puzzle_challenge",
		Victory:        true,
		WavesCleared:   3,
		RewardSilver:   1000,
		RewardHonor:    30,
		PuzzleID:       puzResp.Puzzle.PuzzleID,
		IsPuzzleVerify: true,
		SpiritSpent:    120,
		ParticipantIDs: []string{loginB.PlayerID},
	}
	settleByB.Signature = tokens.SignMessage("m_forged_verify|" + cityResp.City.CityID + "|puzzle_challenge|true|3|1000|30|" + puzResp.Puzzle.PuzzleID + "|true|120")
	bSettleRaw, _ := json.Marshal(settleByB)
	postJSON("/api/v1/internal/defense-settle", "", bSettleRaw, nil)
	if len(hub.Workshop().ListPuzzles(loginB.PlayerID, puzResp.Puzzle.ShareCode)) != 0 {
		t.Fatalf("non-author verify clear must not publish draft puzzle")
	}

	settleByAuthor := domain.DefenseSettleRequest{
		MatchID:        "m_author_verify",
		CityID:         cityResp.City.CityID,
		Mode:           "puzzle_challenge",
		Victory:        true,
		WavesCleared:   3,
		RewardSilver:   1000,
		RewardHonor:    30,
		PuzzleID:       puzResp.Puzzle.PuzzleID,
		IsPuzzleVerify: true,
		SpiritSpent:    110,
		ParticipantIDs: []string{loginA.PlayerID},
	}
	settleByAuthor.Signature = tokens.SignMessage("m_author_verify|" + cityResp.City.CityID + "|puzzle_challenge|true|3|1000|30|" + puzResp.Puzzle.PuzzleID + "|true|110")
	aSettleRaw, _ := json.Marshal(settleByAuthor)
	postJSON("/api/v1/internal/defense-settle", "", aSettleRaw, nil)
	if got := hub.Workshop().ListPuzzles(loginB.PlayerID, puzResp.Puzzle.ShareCode); len(got) != 1 || got[0].Status != "published" {
		t.Fatalf("expected puzzle published after author verify clear, got %+v", got)
	}
}

func TestAtomicStoreBackupRecoveryAndFullPowerZoneGrowth(t *testing.T) {
	dir := t.TempDir()
	st, err := store.NewFileStore(dir)
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	// 连续保存两次同一城池，生成合法 .bak 备份后蓄意破坏主 JSON
	snap := domain.CitySnapshot{
		CityID:  "city_bak_ok",
		Name:    "安澜仙城",
		OwnerID: "owner_1",
		Width:   24,
		Height:  24,
		Stats: domain.CityStats{
			Treasury:  50000,
			GameYear:  1950,
			GameMonth: 1,
			Budget: domain.BudgetPolicy{
				TaxResidential: 7, TaxCommercial: 7, TaxIndustrial: 7,
				FundingServices: 100, FundingTransport: 100,
			},
		},
	}
	if err := st.Save(snap); err != nil {
		t.Fatalf("first save: %v", err)
	}
	snap.Name = "安澜仙城V2"
	if err := st.Save(snap); err != nil {
		t.Fatalf("second save: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "city_bak_ok.json"), []byte("{corrupt"), 0o644); err != nil {
		t.Fatalf("corrupt primary: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken_city.json"), []byte("{no backup"), 0o644); err != nil {
		t.Fatalf("write broken city: %v", err)
	}
	loaded, err := st.LoadAll()
	if err != nil {
		t.Fatalf("LoadAll should recover healthy cities instead of aborting: %v", err)
	}
	if len(loaded) != 1 || loaded[0].CityID != "city_bak_ok" || loaded[0].SchemaVersion != store.CurrentCitySchemaVersion {
		t.Fatalf("expected backup-recovered city with schemaVersion=1, got %+v", loaded)
	}

	// 满电平配（PowerProduced == PowerDemand == 60）时已规划且连通道路的地块仍可自然生长
	hub, err := actor.NewCityHub(st, time.Hour)
	if err != nil {
		t.Fatalf("NewCityHub: %v", err)
	}
	defer hub.Shutdown()
	ca, ok := hub.Get("city_bak_ok")
	if !ok {
		t.Fatalf("missing recovered city actor")
	}
	owner := &actor.Session{SessionID: "s_owner", PlayerID: "owner_1", Nickname: "测试", Outbound: make(chan string, 64)}
	ca.Join(owner)
	ca.PlaceBuilding(owner, domain.PlaceBuildingPayload{AssetID: "xbld-c8", X: 2, Y: 2, W: 1, H: 1})
	for dx := 0; dx < 6; dx++ {
		ca.PlaceBuilding(owner, domain.PlaceBuildingPayload{AssetID: "xbld-d0", X: 3 + dx*3, Y: 2, W: 3, H: 3})
	}
	ca.PlaceBuilding(owner, domain.PlaceBuildingPayload{AssetID: "xbld-1d", X: 2, Y: 5, W: 1, H: 1})
	ca.PlaceZone(owner, domain.PlaceZonePayload{ZoneID: "zone-residential-dense", X: 3, Y: 5})
	beforeTick := ca.Snapshot()
	if beforeTick.Stats.PowerProduced != 60 || beforeTick.Stats.PowerDemand != 60 {
		t.Fatalf("expected 60/60 exact power parity before tick, got produced=%d demand=%d", beforeTick.Stats.PowerProduced, beforeTick.Stats.PowerDemand)
	}
	ca.ForceTick()
	sn := ca.Snapshot()
	hasZoneGrowth := false
	for _, b := range sn.Buildings {
		if b.OwnerID == "zone_growth" {
			hasZoneGrowth = true
			break
		}
	}
	if !hasZoneGrowth {
		t.Fatalf("expected zoned tile near road to grow at 100%% power parity (60==60)")
	}
}
