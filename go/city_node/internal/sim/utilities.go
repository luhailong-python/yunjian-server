package sim

import (
	"city_node/internal/domain"
)

// UtilityResult 记录一轮电网与水网 BFS 连通性解算后的结果
type UtilityResult struct {
	PowerProduced   int
	PowerDemand     int
	WaterProduced   int
	WaterDemand     int
	PoweredTiles    map[[2]int]bool
	WateredTiles    map[[2]int]bool
	UnpoweredCoords []domain.Coord
	WateredCoords   []domain.Coord
}

// ComputeUtilities 执行电网与地下供水管网的 BFS 连通解算（权威服务端计算）
func ComputeUtilities(
	width, height int,
	terrain map[[2]int]domain.TileCell,
	buildings map[string]domain.BuildingInstance,
	occupancy map[[2]int]string,
	underground map[[2]int]domain.UndergroundCell,
) UtilityResult {
	res := UtilityResult{
		PoweredTiles: make(map[[2]int]bool),
		WateredTiles: make(map[[2]int]bool),
	}

	// 1. 统计总产电/耗电、产水/耗水，并找出所有供电起点与供水起点
	powerQueue := make([][2]int, 0, 32)
	waterQueue := make([][2]int, 0, 32)

	for _, b := range buildings {
		rule, ok := domain.LookupBuildingRule(b.AssetID, b.W, b.H)
		if !ok {
			continue
		}
		res.PowerProduced += rule.PowerProduced
		res.PowerDemand += rule.PowerDemand
		res.WaterProduced += rule.WaterProduced
		res.WaterDemand += rule.WaterDemand

		if rule.PowerProduced > 0 {
			for dx := 0; dx < maxInt(1, b.W); dx++ {
				for dy := 0; dy < maxInt(1, b.H); dy++ {
					pt := [2]int{b.X + dx, b.Y + dy}
					if !res.PoweredTiles[pt] {
						res.PoweredTiles[pt] = true
						powerQueue = append(powerQueue, pt)
					}
				}
			}
		}
		if rule.WaterProduced > 0 {
			for dx := 0; dx < maxInt(1, b.W); dx++ {
				for dy := 0; dy < maxInt(1, b.H); dy++ {
					pt := [2]int{b.X + dx, b.Y + dy}
					if !res.WateredTiles[pt] {
						res.WateredTiles[pt] = true
						waterQueue = append(waterQueue, pt)
					}
				}
			}
		}
	}

	// 2. 电网 BFS：沿电厂 -> 输电线 / 建筑相邻格传导（当总发电量 > 0 时有效）
	if res.PowerProduced > 0 {
		for head := 0; head < len(powerQueue); head++ {
			cur := powerQueue[head]
			for _, nb := range Neighbors4(cur[0], cur[1]) {
				if nb[0] < 0 || nb[1] < 0 || nb[0] >= width || nb[1] >= height {
					continue
				}
				if res.PoweredTiles[nb] {
					continue
				}
				occID := occupancy[nb]
				if occID == "" {
					continue
				}
				b, exists := buildings[occID]
				if !exists {
					continue
				}
				// 道路本身不传导电力，但输电线与各类建筑可以传导
				if IsRoadAsset(b.AssetID) {
					continue
				}
				res.PoweredTiles[nb] = true
				powerQueue = append(powerQueue, nb)
			}
		}
	}

	// 3. 地下供水 BFS：水厂/水塔 -> 地下水管连通传播，并对水管周围半径 2 格提供地面供水覆盖
	wateredPipes := make(map[[2]int]bool)
	if res.WaterProduced > 0 {
		pipeQueue := make([][2]int, 0, len(waterQueue))
		// 水厂/水塔所在格及紧邻格上的地下水管均视为接入水源
		for _, src := range waterQueue {
			if _, hasPipe := underground[src]; hasPipe && !wateredPipes[src] {
				wateredPipes[src] = true
				pipeQueue = append(pipeQueue, src)
			}
			for _, nb := range Neighbors4(src[0], src[1]) {
				if _, hasPipe := underground[nb]; hasPipe && !wateredPipes[nb] {
					wateredPipes[nb] = true
					pipeQueue = append(pipeQueue, nb)
				}
			}
		}
		for head := 0; head < len(pipeQueue); head++ {
			cur := pipeQueue[head]
			for _, nb := range Neighbors4(cur[0], cur[1]) {
				if nb[0] < 0 || nb[1] < 0 || nb[0] >= width || nb[1] >= height {
					continue
				}
				if wateredPipes[nb] {
					continue
				}
				if _, hasPipe := underground[nb]; hasPipe {
					wateredPipes[nb] = true
					pipeQueue = append(pipeQueue, nb)
				}
			}
		}
		// 更新每个地下管网格的通水状态，并向地表半径 2 格辐射供水覆盖
		for coord, cell := range underground {
			cell.Watered = wateredPipes[coord]
			underground[coord] = cell
			if cell.Watered {
				for dx := -2; dx <= 2; dx++ {
					for dy := -2; dy <= 2; dy++ {
						if absInt(dx)+absInt(dy) > 2 {
							continue
						}
						nx, ny := coord[0]+dx, coord[1]+dy
						if nx >= 0 && ny >= 0 && nx < width && ny < height {
							res.WateredTiles[[2]int{nx, ny}] = true
						}
					}
				}
			}
		}
		// 水厂/水塔自身也提供半径 2 格供水
		for _, src := range waterQueue {
			for dx := -2; dx <= 2; dx++ {
				for dy := -2; dy <= 2; dy++ {
					if absInt(dx)+absInt(dy) > 2 {
						continue
					}
					nx, ny := src[0]+dx, src[1]+dy
					if nx >= 0 && ny >= 0 && nx < width && ny < height {
						res.WateredTiles[[2]int{nx, ny}] = true
					}
				}
			}
		}
	}

	// 4. 回填每个建筑的 Powered / Watered 权威状态，收集断电告警坐标
	powerEnough := res.PowerProduced >= res.PowerDemand && res.PowerProduced > 0
	for id, b := range buildings {
		rule, ok := domain.LookupBuildingRule(b.AssetID, b.W, b.H)
		if !ok {
			continue
		}
		if rule.PowerDemand == 0 {
			b.Powered = true
		} else {
			connected := false
			for dx := 0; dx < maxInt(1, b.W) && !connected; dx++ {
				for dy := 0; dy < maxInt(1, b.H); dy++ {
					if res.PoweredTiles[[2]int{b.X + dx, b.Y + dy}] {
						connected = true
						break
					}
				}
			}
			b.Powered = connected && powerEnough
			if !b.Powered {
				res.UnpoweredCoords = append(res.UnpoweredCoords, domain.Coord{X: b.X, Y: b.Y})
			}
		}

		if rule.WaterDemand == 0 {
			b.Watered = true
		} else {
			served := false
			for dx := 0; dx < maxInt(1, b.W) && !served; dx++ {
				for dy := 0; dy < maxInt(1, b.H); dy++ {
					if res.WateredTiles[[2]int{b.X + dx, b.Y + dy}] {
						served = true
						break
					}
				}
			}
			b.Watered = served
		}
		buildings[id] = b
	}

	// 输出已供水地表坐标（跳过水域格以节省带宽）
	for coord := range res.WateredTiles {
		if t, ok := terrain[coord]; ok && t.TerrainID == "xter-10" {
			continue
		}
		res.WateredCoords = append(res.WateredCoords, domain.Coord{X: coord[0], Y: coord[1]})
	}
	return res
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
