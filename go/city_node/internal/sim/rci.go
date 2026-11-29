package sim

import (
	"strings"

	"city_node/internal/domain"
)

// ComputeRCIDemand 根据当前税率、已有建筑配比与供电供水状态计算 R/C/I 需求条（-100..+100）
func ComputeRCIDemand(buildings map[string]domain.BuildingInstance, budget domain.BudgetPolicy, powerProduced, powerDemand int) (int, int, int) {
	var resCount, comCount, indCount int
	for _, b := range buildings {
		switch ClassifyBuildingRole(b.AssetID) {
		case "R":
			resCount++
		case "C":
			comCount++
		case "I":
			indCount++
		}
	}

	taxPenaltyR := (budget.TaxResidential - 7) * 9
	taxPenaltyC := (budget.TaxCommercial - 7) * 9
	taxPenaltyI := (budget.TaxIndustrial - 7) * 9

	// 基础平衡需求：住宅拉动商工，商工提供就业反哺住宅
	r := 55 + (comCount+indCount-resCount)*10 - taxPenaltyR
	c := 45 + (resCount*2/3-comCount)*12 - taxPenaltyC
	i := 50 + (resCount*2/3-indCount)*12 - taxPenaltyI

	if powerProduced < powerDemand {
		r -= 30
		c -= 30
		i -= 30
	}
	return clamp(r, -100, 100), clamp(c, -100, 100), clamp(i, -100, 100)
}

func ClassifyBuildingRole(assetID string) string {
	id := strings.ToLower(assetID)
	switch {
	case id >= "xbld-70" && id <= "xbld-7b":
		return "R"
	case id >= "xbld-7c" && id <= "xbld-83":
		return "C"
	case id >= "xbld-84" && id <= "xbld-8f":
		return "I"
	default:
		return ""
	}
}

// PickGrowthAssetForZone 为满足条件（通电 + 邻近道路 + 正需求）的规划分区挑选真实美术建筑 ID
func PickGrowthAssetForZone(zoneID string, watered bool, tick int64, x, y int) (string, string) {
	idx := int((tick + int64(x*7+y*13)) % 3)
	switch strings.ToLower(zoneID) {
	case "zone-residential-light", "zone-residential-dense":
		if watered && strings.HasSuffix(zoneID, "dense") {
			return "xbld-72", "R"
		}
		choices := [3]string{"xbld-70", "xbld-71", "xbld-72"}
		return choices[idx], "R"
	case "zone-commercial-light", "zone-commercial-dense":
		choices := [3]string{"xbld-7c", "xbld-7d", "xbld-7e"}
		return choices[idx], "C"
	case "zone-industrial-light", "zone-industrial-dense":
		choices := [2]string{"xbld-84", "xbld-85"}
		return choices[idx%2], "I"
	default:
		return "", ""
	}
}

// HasNearbyRoad 检查地格 3 格曼哈顿距离内是否存在道路（模拟道路通达性）
func HasNearbyRoad(x, y, width, height int, occupancy map[[2]int]string, buildings map[string]domain.BuildingInstance) bool {
	for dx := -3; dx <= 3; dx++ {
		for dy := -3; dy <= 3; dy++ {
			if absInt(dx)+absInt(dy) > 3 {
				continue
			}
			nx, ny := x+dx, y+dy
			if nx < 0 || ny < 0 || nx >= width || ny >= height {
				continue
			}
			if occ := occupancy[[2]int{nx, ny}]; occ != "" {
				if b, ok := buildings[occ]; ok && IsRoadAsset(b.AssetID) {
					return true
				}
			}
		}
	}
	return false
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
