package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"city_node/internal/actor"
	"city_node/internal/auth"
	"city_node/internal/domain"
	"city_node/internal/sim"
	"city_node/internal/store"
)

func TestRealRoadTopologyLandmarksAndProsperousStreets(t *testing.T) {
	// 构造一条明显的“U形九曲回廊”道路，终点直通城主府（验证真实连通寻路保真拐点而非按 (x,y) 乱排）
	blds := map[string]domain.BuildingInstance{
		"r1":  {InstanceID: "r1", AssetID: "xbld-1d", X: 2, Y: 4, W: 1, H: 1},
		"r2":  {InstanceID: "r2", AssetID: "xbld-1d", X: 3, Y: 4, W: 1, H: 1},
		"r3":  {InstanceID: "r3", AssetID: "xbld-1d", X: 4, Y: 4, W: 1, H: 1},
		"r4":  {InstanceID: "r4", AssetID: "xbld-1e", X: 4, Y: 5, W: 1, H: 1},
		"r5":  {InstanceID: "r5", AssetID: "xbld-1e", X: 4, Y: 6, W: 1, H: 1},
		"r6":  {InstanceID: "r6", AssetID: "xbld-1d", X: 3, Y: 6, W: 1, H: 1},
		"r7":  {InstanceID: "r7", AssetID: "xbld-1d", X: 2, Y: 6, W: 1, H: 1},
		"r8":  {InstanceID: "r8", AssetID: "xbld-1e", X: 2, Y: 7, W: 1, H: 1},
		"r9":  {InstanceID: "r9", AssetID: "xbld-1e", X: 2, Y: 8, W: 1, H: 1},
		"civ": {InstanceID: "civ", AssetID: "xbld-f3", X: 1, Y: 9, W: 2, H: 2},
		"pwr": {InstanceID: "pwr", AssetID: "xbld-c8", X: 5, Y: 5, W: 1, H: 1},
		"wtr": {InstanceID: "wtr", AssetID: "xbld-dc", X: 3, Y: 7, W: 1, H: 1},
		// 烟火旺街彩蛋：住宅(6,6) 曼哈顿距离<=2内既有商业(7,6)又有游园(6,7)
		"res1": {InstanceID: "res1", AssetID: "xbld-70", X: 6, Y: 6, W: 1, H: 1},
		"com1": {InstanceID: "com1", AssetID: "xbld-7c", X: 7, Y: 6, W: 1, H: 1},
		"prk1": {InstanceID: "prk1", AssetID: "xbld-0d", X: 6, Y: 7, W: 1, H: 1},
		// 孤立住宅不应算旺街
		"res2": {InstanceID: "res2", AssetID: "xbld-70", X: 15, Y: 15, W: 1, H: 1},
	}

	path := sim.ExtractDefenseRoadPath(blds, 24, 24)
	if len(path) < 4 {
		t.Fatalf("expected multi-corner road path, got %+v", path)
	}
	// 起点应为最远入口 (2,4)，终点应为最贴近城主府的 (2,8)，中间必须保留拐点 (4,4) 与 (4,6)
	if path[0].X != 2 || path[0].Y != 4 || path[len(path)-1].X != 2 || path[len(path)-1].Y != 8 {
		t.Fatalf("expected path from (2,4) to (2,8), got %+v", path)
	}
	hasCorner := func(x, y int) bool {
		for _, c := range path {
			if c.X == x && c.Y == y {
				return true
			}
		}
		return false
	}
	if !hasCorner(4, 4) || !hasCorner(4, 6) || !hasCorner(2, 6) {
		t.Fatalf("expected winding corners (4,4),(4,6),(2,6) preserved, got %+v", path)
	}

	lms := sim.ExtractDefenseLandmarks(blds)
	if len(lms) != 3 {
		t.Fatalf("expected 3 landmark nodes (power/water/civic), got %+v", lms)
	}
	if cnt := sim.ComputeProsperousStreetCount(blds); cnt != 1 {
		t.Fatalf("expected 1 prosperous street, got %d", cnt)
	}
}

func TestStage9BookshelfSeriesDeedCelebrationsGiftRevokeAndWorkshop(t *testing.T) {
	tokens := auth.NewTokenManager("stage9-secret", time.Hour)
	st, err := store.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	hub, err := actor.NewCityHub(st, time.Hour)
	if err != nil {
		t.Fatalf("NewCityHub: %v", err)
	}
	defer hub.Shutdown()

	baseTime := time.Date(2026, 12, 8, 10, 0, 0, 0, time.FixedZone("CST", 8*3600))
	hub.Profiles().SetNowFunc(func() time.Time { return baseTime })
	hub.Workshop().SetNowFunc(func() time.Time { return baseTime })

	srv := NewServer("city-s9", "", tokens, hub)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	doJSON := func(method, path, tok string, body any, out any) int {
		var rdr *bytes.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			rdr = bytes.NewReader(raw)
		} else {
			rdr = bytes.NewReader(nil)
		}
		req, _ := http.NewRequest(method, ts.URL+path, rdr)
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", method, path, err)
		}
		defer resp.Body.Close()
		if out != nil {
			_ = json.NewDecoder(resp.Body).Decode(out)
		}
		return resp.StatusCode
	}

	tokA, claimsA, _ := tokens.Issue("mayor_a", "云间甲", "windows_pc")
	tokB, claimsB, _ := tokens.Issue("mayor_b", "仙城乙", "wechat_minigame")
	tokIAA, _, _ := tokens.Issue("mayor_iaa", "纯IAA丙", "wechat_no_isbn")

	// 1. 全目录零数值强校验 + 5期书架 + 2套8.5折系列下发
	var commA domain.ProfileCommerceResponse
	doJSON(http.MethodGet, "/api/v1/profile/commerce", tokA, nil, &commA)
	if !commA.Ok || len(commA.JourneyBooks) != 5 || len(commA.SeriesBundles) != 2 {
		t.Fatalf("expected 5 books and 2 series bundles, got books=%d series=%d", len(commA.JourneyBooks), len(commA.SeriesBundles))
	}
	for _, it := range commA.Catalog {
		if !it.ZeroPayToWin || it.CombatBonus != 0 {
			t.Fatalf("catalog item violates zero P2W: %+v", it)
		}
	}

	// 2. 书架切换与单本经验隔离（只给当前选中书加经验，绝不同时刷 5 本；满 650 自动顺延）
	var selResp domain.ProfileCommerceResponse
	doJSON(http.MethodPost, "/api/v1/profile/journey/select", tokA, domain.SelectJourneyBookRequest{BookID: "book_thunder_trial"}, &selResp)
	if !selResp.Ok || selResp.Profile.ActiveJourneyBookID != "book_thunder_trial" {
		t.Fatalf("select book failed: %+v", selResp)
	}
	hub.Profiles().GrantJourneyXP(claimsA.PlayerID, claimsA.Nickname, 700, 300) // 650 填满卷二 + 50 溢出自动顺延卷三
	profA := hub.Profiles().GetProfile(claimsA.PlayerID, claimsA.Nickname)
	xpByBook := map[string]int{}
	for _, b := range profA.JourneyBooks {
		xpByBook[b.BookID] = b.XP
	}
	if xpByBook["book_spring_fortune"] != 0 || xpByBook["book_thunder_trial"] != 650 || xpByBook["book_frost_river"] != 50 || profA.ActiveJourneyBookID != "book_frost_river" {
		t.Fatalf("unexpected bookshelf xp routing: %+v active=%s", xpByBook, profA.ActiveJourneyBookID)
	}

	// 3. Steam 式按缺口 8.5 折动态补齐包（报价防呆拒错价 + 正确报价补齐且 combatBonus==0）
	doJSON(http.MethodGet, "/api/v1/profile/commerce", tokA, nil, &commA)
	sandboxOffer := commA.SeriesBundles[0]
	if sandboxOffer.Completed || len(sandboxOffer.MissingItemIDs) != 3 { // 新号自带 theme_spring_festival，故缺 3 件
		t.Fatalf("expected 3 missing items in sandbox series, got %+v", sandboxOffer)
	}
	// 错误报价必须被拒
	var badSeries domain.ProfileCommerceResponse
	if code := doJSON(http.MethodPost, "/api/v1/profile/series/buy", tokA, domain.BuySeriesBundleRequest{
		SeriesID:           sandboxOffer.SeriesID,
		ExpectedMissingIDs: sandboxOffer.MissingItemIDs,
		ExpectedPriceCNY:   sandboxOffer.DiscountPriceCNY - 1,
		Source:             "store_direct",
	}, &badSeries); code != http.StatusBadRequest {
		t.Fatalf("expected 400 on stale series price quote, got %d", code)
	}
	// 正确报价补齐成功
	var okSeries domain.ProfileCommerceResponse
	if code := doJSON(http.MethodPost, "/api/v1/profile/series/buy", tokA, domain.BuySeriesBundleRequest{
		SeriesID:           sandboxOffer.SeriesID,
		ExpectedMissingIDs: sandboxOffer.MissingItemIDs,
		ExpectedPriceCNY:   sandboxOffer.DiscountPriceCNY,
		Source:             "store_direct",
	}, &okSeries); code != http.StatusOK || !okSeries.Ok || !okSeries.SeriesBundles[0].Completed || okSeries.Profile.TotalCombatBonus != 0 {
		t.Fatalf("expected series bundle completion, code=%d resp=%+v", code, okSeries)
	}

	// 4. 城池地契整理扩容：免费建 2 座 -> 第 3 座被拒 -> 购买 slot_city_deed -> 第 3 座成功！
	var c1, c2, c3 domain.CreateCityResponse
	if code := doJSON(http.MethodPost, "/api/v1/cities", tokA, domain.CreateCityRequest{Name: "甲城一", Width: 20, Height: 20}, &c1); code != http.StatusCreated {
		t.Fatalf("city 1 failed: %d", code)
	}
	if code := doJSON(http.MethodPost, "/api/v1/cities", tokA, domain.CreateCityRequest{Name: "甲城二", Width: 20, Height: 20}, &c2); code != http.StatusCreated {
		t.Fatalf("city 2 failed: %d", code)
	}
	if code := doJSON(http.MethodPost, "/api/v1/cities", tokA, domain.CreateCityRequest{Name: "甲城三", Width: 20, Height: 20}, &c3); code != http.StatusBadRequest {
		t.Fatalf("expected 3rd city blocked before deed expand, got %d", code)
	}
	var deedResp domain.ProfileCommerceResponse
	if code := doJSON(http.MethodPost, "/api/v1/profile/unlock", tokA, domain.UnlockCommerceItemRequest{ItemID: "slot_city_deed", Source: "cosmetic_coins"}, &deedResp); code != http.StatusOK || deedResp.Profile.ExtraCitySlots != 1 {
		t.Fatalf("unlock city deed failed: code=%d resp=%+v", code, deedResp)
	}
	if code := doJSON(http.MethodPost, "/api/v1/cities", tokA, domain.CreateCityRequest{Name: "甲城三", Width: 20, Height: 20}, &c3); code != http.StatusCreated {
		t.Fatalf("expected 3rd city created after deed, got %d", code)
	}

	// 5. 全城同乐烟花：燃放 -> 广播与登报 -> 好友领礼幂等防重 -> 周封顶防蹲点
	var castResp domain.CastCelebrationResponse
	if code := doJSON(http.MethodPost, "/api/v1/world/celebrate", tokA, domain.CastCelebrationRequest{
		CityID: c1.City.CityID, ItemID: "celebrate_lantern", Greeting: "恭贺新禧！",
	}, &castResp); code != http.StatusOK || !castResp.Ok || castResp.Event == nil {
		t.Fatalf("cast lantern failed: code=%d resp=%+v", code, castResp)
	}
	var claimB domain.ClaimCelebrationResponse
	if code := doJSON(http.MethodPost, "/api/v1/world/celebrate/claim", tokB, domain.ClaimCelebrationRequest{EventID: castResp.Event.EventID}, &claimB); code != http.StatusOK || !claimB.Ok || claimB.CoinsGranted != 15 {
		t.Fatalf("claim celebration failed: code=%d resp=%+v", code, claimB)
	}
	// 同一场重复领取必须拒绝
	if code := doJSON(http.MethodPost, "/api/v1/world/celebrate/claim", tokB, domain.ClaimCelebrationRequest{EventID: castResp.Event.EventID}, nil); code != http.StatusBadRequest {
		t.Fatalf("expected duplicate celebration claim rejected, got %d", code)
	}

	// 6. 好友赠礼升级（送永久免广告卡）+ 防重复送 + 渠道退款精准收回位图
	var giftResp domain.GiftCosmeticResponse
	if code := doJSON(http.MethodPost, "/api/v1/profile/gift", tokA, domain.GiftCosmeticRequest{
		TargetPlayerID: claimsB.PlayerID, TargetNickname: claimsB.Nickname, ItemID: "entitlement_ad_free_forever",
	}, &giftResp); code != http.StatusOK || !giftResp.Ok || giftResp.GiftID == "" {
		t.Fatalf("gift ad-free card failed: code=%d resp=%+v", code, giftResp)
	}
	// 重复赠送必须拦截
	if code := doJSON(http.MethodPost, "/api/v1/profile/gift", tokA, domain.GiftCosmeticRequest{
		TargetPlayerID: claimsB.PlayerID, TargetNickname: claimsB.Nickname, ItemID: "entitlement_ad_free_forever",
	}, nil); code != http.StatusBadRequest {
		t.Fatalf("expected duplicate gift rejected, got %d", code)
	}
	if !hub.Profiles().GetProfile(claimsB.PlayerID, claimsB.Nickname).AdFreeForever {
		t.Fatalf("expected B to own AdFreeForever after gift")
	}
	// 退款精准收回
	var revResp domain.RevokeGiftResponse
	if code := doJSON(http.MethodPost, "/api/v1/profile/gift/revoke", tokA, domain.RevokeGiftRequest{
		TargetPlayerID: claimsB.PlayerID, GiftID: giftResp.GiftID, Reason: "chargeback_test",
	}, &revResp); code != http.StatusOK || !revResp.Ok {
		t.Fatalf("revoke gift failed: code=%d resp=%+v", code, revResp)
	}
	if hub.Profiles().GetProfile(claimsB.PlayerID, claimsB.Nickname).AdFreeForever {
		t.Fatalf("expected B AdFreeForever cleared after revoke")
	}

	// 7. 无版号纯 IAA 小游戏合规硬闸：物理拒绝真钱直购与赠礼，允许自愿激励灾后一键快修
	var iaaComm domain.ProfileCommerceResponse
	doJSON(http.MethodGet, "/api/v1/profile/commerce", tokIAA, nil, &iaaComm)
	if iaaComm.CommercePolicy.DirectStoreEnabled || iaaComm.CommercePolicy.GiftEnabled || !iaaComm.CommercePolicy.VoluntaryAdEnabled {
		t.Fatalf("unexpected no-isbn policy: %+v", iaaComm.CommercePolicy)
	}
	if code := doJSON(http.MethodPost, "/api/v1/profile/unlock", tokIAA, domain.UnlockCommerceItemRequest{ItemID: "pass_evergreen_journey", Source: "store_direct"}, nil); code != http.StatusBadRequest {
		t.Fatalf("expected no-isbn direct store unlock blocked, got %d", code)
	}
	var adRepair domain.VoluntaryRewardedAdResponse
	if code := doJSON(http.MethodPost, "/api/v1/profile/rewarded-ad", tokIAA, domain.VoluntaryRewardedAdRequest{Placement: "city_quick_repair", TargetItemID: c1.City.CityID}, &adRepair); code != http.StatusOK || !adRepair.Ok {
		t.Fatalf("expected voluntary city_quick_repair allowed, code=%d resp=%+v", code, adRepair)
	}

	// 8. 千城演阵坊（UGC 考题草稿 -> 陌生人不可见 -> 作者自证通关 HMAC 转正上架 -> 陌生人破关并点赞）
	var puzResp domain.CreatePuzzleResponse
	if code := doJSON(http.MethodPost, "/api/v1/workshop/puzzles", tokA, domain.CreatePuzzleRequest{
		CityID: c1.City.CityID, Title: "九曲八卦迎春阵", StartSpirit: 140,
	}, &puzResp); code != http.StatusCreated || !puzResp.Ok || puzResp.Puzzle.Status != "draft" || len(puzResp.Puzzle.ShareCode) != 6 {
		t.Fatalf("create draft puzzle failed: code=%d resp=%+v", code, puzResp)
	}
	// 草稿期陌生人按码查询必须 404
	if code := doJSON(http.MethodGet, "/api/v1/workshop/puzzles?code="+puzResp.Puzzle.ShareCode, tokB, nil, nil); code != http.StatusNotFound {
		t.Fatalf("draft puzzle must not be visible to stranger, got %d", code)
	}
	// 作者自证通关经 HMAC 签名回调转正发布
	midVerify := "match_verify_1"
	canonVerify := fmt.Sprintf("%s|%s|%s|%t|%d|%d|%d|%s|%t|%d", midVerify, c1.City.CityID, "puzzle_challenge", true, 3, 1800, 60, puzResp.Puzzle.PuzzleID, true, 120)
	if code := doJSON(http.MethodPost, "/api/v1/internal/defense-settle", "", domain.DefenseSettleRequest{
		MatchID: midVerify, CityID: c1.City.CityID, Mode: "puzzle_challenge", Victory: true, WavesCleared: 3, RewardSilver: 1800, RewardHonor: 60,
		ParticipantIDs: []string{claimsA.PlayerID}, PuzzleID: puzResp.Puzzle.PuzzleID, IsPuzzleVerify: true, SpiritSpent: 120,
		Signature: tokens.SignMessage(canonVerify),
	}, nil); code != http.StatusOK {
		t.Fatalf("puzzle verify settle failed: %d", code)
	}
	// 转正后陌生人 B 可按 6 位码查到并看到题主城池外观
	var listB domain.ListPuzzlesResponse
	if code := doJSON(http.MethodGet, "/api/v1/workshop/puzzles?code="+puzResp.Puzzle.ShareCode, tokB, nil, &listB); code != http.StatusOK || len(listB.Puzzles) != 1 || listB.Puzzles[0].Status != "published" {
		t.Fatalf("expected published puzzle visible to B, code=%d resp=%+v", code, listB)
	}
	// 未通关前 B 点赞必须拒绝
	if code := doJSON(http.MethodPost, "/api/v1/workshop/puzzles/like", tokB, domain.LikePuzzleRequest{PuzzleID: puzResp.Puzzle.PuzzleID}, nil); code != http.StatusBadRequest {
		t.Fatalf("expected like before clear rejected, got %d", code)
	}
	// B 通关刷新最少灵力纪录 95 后点赞成功（重复点赞被拒）
	midB := "match_puz_b"
	canonB := fmt.Sprintf("%s|%s|%s|%t|%d|%d|%d|%s|%t|%d", midB, c1.City.CityID, "puzzle_challenge", true, 3, 1800, 60, puzResp.Puzzle.PuzzleID, false, 95)
	doJSON(http.MethodPost, "/api/v1/internal/defense-settle", "", domain.DefenseSettleRequest{
		MatchID: midB, CityID: c1.City.CityID, Mode: "puzzle_challenge", Victory: true, WavesCleared: 3, RewardSilver: 1800, RewardHonor: 60,
		ParticipantIDs: []string{claimsB.PlayerID}, PuzzleID: puzResp.Puzzle.PuzzleID, IsPuzzleVerify: false, SpiritSpent: 95,
		Signature: tokens.SignMessage(canonB),
	}, nil)
	var likeResp domain.LikePuzzleResponse
	if code := doJSON(http.MethodPost, "/api/v1/workshop/puzzles/like", tokB, domain.LikePuzzleRequest{PuzzleID: puzResp.Puzzle.PuzzleID}, &likeResp); code != http.StatusOK || !likeResp.Ok || likeResp.LikeCount != 1 {
		t.Fatalf("expected B like ok, code=%d resp=%+v", code, likeResp)
	}
	if code := doJSON(http.MethodPost, "/api/v1/workshop/puzzles/like", tokB, domain.LikePuzzleRequest{PuzzleID: puzResp.Puzzle.PuzzleID}, nil); code != http.StatusBadRequest {
		t.Fatalf("expected duplicate like rejected, got %d", code)
	}
	doJSON(http.MethodGet, "/api/v1/workshop/puzzles?code="+puzResp.Puzzle.ShareCode, tokB, nil, &listB)
	if listB.Puzzles[0].BestSpiritSpent != 95 || listB.Puzzles[0].ClearCount != 2 {
		t.Fatalf("expected bestSpirit=95 and clears=2, got %+v", listB.Puzzles[0])
	}
}
