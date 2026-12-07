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
	"city_node/internal/store"
)

func TestInfiniteSeasonCycleRetroRecallFestival3WinsAndRolloverCap(t *testing.T) {
	// 1. 纯规则校验：5 个 28 天主题周期无限轮换且零 Pay-to-Win
	anchor := time.Date(2026, 11, 30, 6, 0, 0, 0, time.FixedZone("CST", 8*3600))
	seen := make(map[string]bool)
	for term := 0; term < 6; term++ {
		st := domain.ResolveActiveSeason(anchor.Add(time.Duration(term*28*24) * time.Hour))
		if st.SeasonTerm != term+1 || !st.ZeroDailyChore || !st.ZeroPayToWin || st.Theme.CombatBonus != 0 {
			t.Fatalf("unexpected season term %d: %+v", term+1, st)
		}
		seen[st.Theme.SeasonID] = true
	}
	if len(seen) != 5 {
		t.Fatalf("expected 5 rotating season themes, got %d", len(seen))
	}

	// 2. 3 周滚存蓄水池纯规则（新号=14，2周后=+28封顶42，时钟回拨不膨胀）
	w1, rem1 := domain.ResolveRolloverAdQuota(0, 0, anchor)
	if rem1 != 14 {
		t.Fatalf("expected initial weekly quota 14, got %d", rem1)
	}
	// 花掉 4 次剩 10，隔 3 周回来滚存封顶 42（不丢额度也不超上限）
	w4, rem4 := domain.ResolveRolloverAdQuota(w1, 10, anchor.Add(21*24*time.Hour))
	if w4 <= w1 || rem4 != 42 {
		t.Fatalf("expected rollover cap 42 after 3 weeks, got w4=%d rem=%d", w4, rem4)
	}
	// 抗时钟回拨
	_, remBack := domain.ResolveRolloverAdQuota(w4, 20, anchor)
	if remBack != 20 {
		t.Fatalf("clock rollback must preserve remaining 20, got %d", remBack)
	}

	// 3. 完整 HTTP + Settlement 闭环：瑞兽迎春 3 胜领徽章 + 满 12 点自动溢出追忆往季徽章 + 换季不收回旧徽章
	tokens := auth.NewTokenManager("test-secret", time.Hour)
	st, err := store.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	hub, err := actor.NewCityHub(st, time.Hour)
	if err != nil {
		t.Fatalf("NewCityHub: %v", err)
	}
	defer hub.Shutdown()
	srv := NewServer("city-test", "", tokens, hub)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	clock := anchor
	hub.Profiles().SetNowFunc(func() time.Time { return clock })

	// 公开查询当前赛季
	sResp, err := http.Get(ts.URL + "/api/v1/season/current")
	if err != nil {
		t.Fatalf("GET /api/v1/season/current: %v", err)
	}
	var seasonOut domain.SeasonStatusResponse
	_ = json.NewDecoder(sResp.Body).Decode(&seasonOut)
	_ = sResp.Body.Close()
	if !seasonOut.Ok || seasonOut.ActiveSeason.SeasonTerm != 1 || len(seasonOut.AllSeasonThemes) != 5 {
		t.Fatalf("unexpected season status: %+v", seasonOut)
	}

	// 登录账号并指定往季追忆目标 season_thunder_trial
	tok, claims, _ := tokens.Issue("hero_recall", "青云道长", "windows_pc")
	recallBody, _ := json.Marshal(domain.SetRecallBadgeRequest{TargetSeasonID: "season_thunder_trial"})
	rReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/profile/season/recall", bytes.NewReader(recallBody))
	rReq.Header.Set("Authorization", "Bearer "+tok)
	rResp, _ := http.DefaultClient.Do(rReq)
	var recallOut domain.ProfileCommerceResponse
	_ = json.NewDecoder(rResp.Body).Decode(&recallOut)
	_ = rResp.Body.Close()
	if !recallOut.Ok || recallOut.Profile.RecallTargetSeasonID != "season_thunder_trial" {
		t.Fatalf("set recall target failed: %+v", recallOut)
	}

	// 模拟 8 场瑞兽迎春胜利结算（无每日上限）：
	// - 第 3 胜永久解锁 badge_festival_nian
	// - 第 4 胜满 12 点解锁当季 badge_season_spring_fortune
	// - 第 5~8 胜溢出 12 点自动免费解锁追忆目标 badge_season_thunder_trial
	for i := 1; i <= 8; i++ {
		mid := fmt.Sprintf("m_fest_%d", i)
		canonical := fmt.Sprintf("%s|%s|%s|%t|%d|%d|%d", mid, "yunjian-main", "festival_beast", true, 3, 2500, 90)
		raw, _ := json.Marshal(domain.DefenseSettleRequest{
			MatchID:        mid,
			CityID:         "yunjian-main",
			Mode:           "festival_beast",
			Victory:        true,
			WavesCleared:   3,
			RewardSilver:   2500,
			RewardHonor:    90,
			Headline:       "瑞兽迎春告捷",
			ParticipantIDs: []string{claims.PlayerID},
			Signature:      tokens.SignMessage(canonical),
		})
		res, err := http.Post(ts.URL+"/api/v1/internal/defense-settle", "application/json", bytes.NewReader(raw))
		if err != nil || res.StatusCode != http.StatusOK {
			t.Fatalf("settle %d failed: err=%v status=%d", i, err, res.StatusCode)
		}
		_ = res.Body.Close()
	}

	prof := hub.Profiles().GetProfile(claims.PlayerID, claims.Nickname)
	if prof.FestivalBeastWins != 8 || !prof.FestivalBadgeUnlocked {
		t.Fatalf("expected festival badge unlocked with 8 wins, got %+v", prof)
	}
	hasBadge := func(id string) bool {
		for _, b := range prof.UnlockedSeasonBadges {
			if b == id {
				return true
			}
		}
		return false
	}
	if !hasBadge(domain.FestivalBeastBadgeID) || !hasBadge("badge_season_spring_fortune") || !hasBadge("badge_season_thunder_trial") {
		t.Fatalf("expected festival + current + recalled badges permanently unlocked, got %v", prof.UnlockedSeasonBadges)
	}

	// 快进 28 天切入第 2 届：当届轻进度归 0，永久徽章绝不收回，且 3 周蓄水池自动滚存到 42！
	clock = clock.Add(28 * 24 * time.Hour)
	profTerm2 := hub.Profiles().GetProfile(claims.PlayerID, claims.Nickname)
	if profTerm2.SeasonTerm != 2 || profTerm2.SeasonPoints != 0 {
		t.Fatalf("expected term 2 with reset 0/12 points, got term=%d pts=%d", profTerm2.SeasonTerm, profTerm2.SeasonPoints)
	}
	if len(profTerm2.UnlockedSeasonBadges) < 3 || profTerm2.RolloverAdQuotaRemaining != 42 || profTerm2.TotalCombatBonus != 0 {
		t.Fatalf("expected permanent badges retained, rollover=42, combatBonus=0, got %+v", profTerm2)
	}
}
