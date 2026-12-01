package domain

import "strings"

// BuildingRule 定义服务端权威校验的建筑占地、造价与产耗参数
// 资产 ID 与 OpenSC2K_20261026_061035 美术交付清单保持一致
type BuildingRule struct {
	AssetID       string
	FootprintW    int
	FootprintH    int
	BuildCost     int64
	PopCapacity   int
	PowerProduced int
	PowerDemand   int
	WaterProduced int
	WaterDemand   int
	TaxPerTick    int64
}

var knownRules = map[string]BuildingRule{
	// 住宅
	"xbld-70": {AssetID: "xbld-70", FootprintW: 1, FootprintH: 1, BuildCost: 120, PopCapacity: 40, PowerDemand: 2, WaterDemand: 2, TaxPerTick: 18},
	"xbld-71": {AssetID: "xbld-71", FootprintW: 1, FootprintH: 1, BuildCost: 180, PopCapacity: 65, PowerDemand: 3, WaterDemand: 3, TaxPerTick: 28},
	"xbld-72": {AssetID: "xbld-72", FootprintW: 1, FootprintH: 1, BuildCost: 240, PopCapacity: 90, PowerDemand: 4, WaterDemand: 4, TaxPerTick: 40},
	// 商业
	"xbld-7c": {AssetID: "xbld-7c", FootprintW: 1, FootprintH: 1, BuildCost: 200, PopCapacity: 15, PowerDemand: 4, WaterDemand: 2, TaxPerTick: 45},
	"xbld-7d": {AssetID: "xbld-7d", FootprintW: 1, FootprintH: 1, BuildCost: 260, PopCapacity: 25, PowerDemand: 5, WaterDemand: 3, TaxPerTick: 60},
	"xbld-7e": {AssetID: "xbld-7e", FootprintW: 1, FootprintH: 1, BuildCost: 220, PopCapacity: 18, PowerDemand: 4, WaterDemand: 2, TaxPerTick: 52},
	// 工业
	"xbld-84": {AssetID: "xbld-84", FootprintW: 1, FootprintH: 1, BuildCost: 250, PopCapacity: 10, PowerDemand: 6, WaterDemand: 4, TaxPerTick: 70},
	"xbld-85": {AssetID: "xbld-85", FootprintW: 1, FootprintH: 1, BuildCost: 300, PopCapacity: 12, PowerDemand: 7, WaterDemand: 5, TaxPerTick: 85},
	// 基础设施
	"xbld-1d": {AssetID: "xbld-1d", FootprintW: 1, FootprintH: 1, BuildCost: 20},
	"xbld-1e": {AssetID: "xbld-1e", FootprintW: 1, FootprintH: 1, BuildCost: 20},
	"xbld-0e": {AssetID: "xbld-0e", FootprintW: 1, FootprintH: 1, BuildCost: 15},
	// 电力与供水
	"xbld-c8": {AssetID: "xbld-c8", FootprintW: 1, FootprintH: 1, BuildCost: 400, PowerProduced: 60},
	"xbld-c9": {AssetID: "xbld-c9", FootprintW: 4, FootprintH: 4, BuildCost: 2400, PowerProduced: 450},
	"xbld-dc": {AssetID: "xbld-dc", FootprintW: 1, FootprintH: 1, BuildCost: 350, WaterProduced: 60, PowerDemand: 2},
	"xbld-eb": {AssetID: "xbld-eb", FootprintW: 2, FootprintH: 2, BuildCost: 900, WaterProduced: 180, PowerDemand: 4},
	// 市政与奖励建筑
	"xbld-d0": {AssetID: "xbld-d0", FootprintW: 3, FootprintH: 3, BuildCost: 1800, PopCapacity: 120, PowerDemand: 10, WaterDemand: 8, TaxPerTick: 90},
	"xbld-d1": {AssetID: "xbld-d1", FootprintW: 3, FootprintH: 3, BuildCost: 1500, PopCapacity: 80, PowerDemand: 8, WaterDemand: 8, TaxPerTick: 40},
	"xbld-d2": {AssetID: "xbld-d2", FootprintW: 3, FootprintH: 3, BuildCost: 1400, PopCapacity: 60, PowerDemand: 8, WaterDemand: 6, TaxPerTick: 35},
	"xbld-d3": {AssetID: "xbld-d3", FootprintW: 3, FootprintH: 3, BuildCost: 1500, PopCapacity: 60, PowerDemand: 8, WaterDemand: 8, TaxPerTick: 35},
	"xbld-d6": {AssetID: "xbld-d6", FootprintW: 3, FootprintH: 3, BuildCost: 1400, PopCapacity: 90, PowerDemand: 6, WaterDemand: 6, TaxPerTick: 45},
	"xbld-f3": {AssetID: "xbld-f3", FootprintW: 2, FootprintH: 2, BuildCost: 1200, PopCapacity: 50, PowerDemand: 4, WaterDemand: 4, TaxPerTick: 65},
	"xbld-f5": {AssetID: "xbld-f5", FootprintW: 2, FootprintH: 2, BuildCost: 1100, PopCapacity: 60, PowerDemand: 4, WaterDemand: 4, TaxPerTick: 55},
	"xbld-f8": {AssetID: "xbld-f8", FootprintW: 3, FootprintH: 3, BuildCost: 1900, PopCapacity: 100, PowerDemand: 8, WaterDemand: 6, TaxPerTick: 95},
	// 公园与自然
	"xbld-0d": {AssetID: "xbld-0d", FootprintW: 1, FootprintH: 1, BuildCost: 60, PopCapacity: 10, TaxPerTick: 5},
	"xbld-06": {AssetID: "xbld-06", FootprintW: 1, FootprintH: 1, BuildCost: 15},
	"xbld-07": {AssetID: "xbld-07", FootprintW: 1, FootprintH: 1, BuildCost: 15},
	"xbld-08": {AssetID: "xbld-08", FootprintW: 1, FootprintH: 1, BuildCost: 15},
}

// LookupBuildingRule 查找权威建筑规则；对于美术包中其余合法 xbld-* 资产，按占地给默认规则并做安全边界校验
func LookupBuildingRule(assetID string, reqW, reqH int) (BuildingRule, bool) {
	id := strings.ToLower(strings.TrimSpace(assetID))
	if r, ok := knownRules[id]; ok {
		return r, true
	}
	if !strings.HasPrefix(id, "xbld-") || len(id) > 24 {
		return BuildingRule{}, false
	}
	w, h := reqW, reqH
	if w < 1 || w > 4 {
		w = 1
	}
	if h < 1 || h > 4 {
		h = 1
	}
	return BuildingRule{
		AssetID:     id,
		FootprintW:  w,
		FootprintH:  h,
		BuildCost:   int64(100 * w * h),
		PopCapacity: 20 * w * h,
		PowerDemand: 2 * w * h,
		WaterDemand: 2 * w * h,
		TaxPerTick:  int64(15 * w * h),
	}, true
}
