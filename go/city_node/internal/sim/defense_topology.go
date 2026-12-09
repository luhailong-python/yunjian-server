package sim

import (
	"sort"
	"strings"

	"city_node/internal/domain"
)

// ExtractDefenseRoadPath 从城池真实道路网提取连通主干路径（4邻接最大连通分量 + 双趟BFS最长路 + 优先通向城主府/市政地标 + 拐点保真抽稀）。
// 彻底取代按 (x, y) 粗暴排序抽点，让玩家修筑的“九曲回廊”与“双桥瓶颈”真实成为守城妖潮的行军路线。
func ExtractDefenseRoadPath(buildings map[string]domain.BuildingInstance, w, h int) []domain.Coord {
	roadSet := make(map[[2]int]bool)
	var civicCenters [][2]int
	for _, b := range buildings {
		if IsRoadAsset(b.AssetID) {
			roadSet[[2]int{b.X, b.Y}] = true
			continue
		}
		if isCivicLandmarkAsset(b.AssetID) {
			civicCenters = append(civicCenters, [2]int{b.X + b.W/2, b.Y + b.H/2})
		}
	}
	if len(roadSet) < 3 {
		return defaultRoadCoords(w, h)
	}

	// 1. 寻找最大 4-邻接连通道路分量（保证路径 100% 沿真实路网连续行进，不穿墙瞬移）
	visited := make(map[[2]int]bool, len(roadSet))
	var bestComp [][2]int
	keys := make([][2]int, 0, len(roadSet))
	for pt := range roadSet {
		keys = append(keys, pt)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i][0] != keys[j][0] {
			return keys[i][0] < keys[j][0]
		}
		return keys[i][1] < keys[j][1]
	})

	for _, start := range keys {
		if visited[start] {
			continue
		}
		queue := [][2]int{start}
		visited[start] = true
		comp := [][2]int{start}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, nb := range Neighbors4(cur[0], cur[1]) {
				if roadSet[nb] && !visited[nb] {
					visited[nb] = true
					queue = append(queue, nb)
					comp = append(comp, nb)
				}
			}
		}
		if len(comp) > len(bestComp) {
			bestComp = comp
		}
	}

	if len(bestComp) < 3 {
		return defaultRoadCoords(w, h)
	}

	compSet := make(map[[2]int]bool, len(bestComp))
	for _, pt := range bestComp {
		compSet[pt] = true
	}

	// 2. 选择终点（优先最靠近城主府/市政地标的道路格，否则取连通分量最远端）
	var goal [2]int
	hasGoal := false
	if len(civicCenters) > 0 {
		bestDist := 1 << 30
		for _, pt := range bestComp {
			for _, cc := range civicCenters {
				d := absInt(pt[0]-cc[0]) + absInt(pt[1]-cc[1])
				if d < bestDist || (d == bestDist && (pt[0] < goal[0] || (pt[0] == goal[0] && pt[1] < goal[1]))) {
					bestDist = d
					goal = pt
					hasGoal = true
				}
			}
		}
	}

	var startPt [2]int
	var parent map[[2]int][2]int
	if hasGoal {
		// 从地标旁道路格反向 BFS 找最远入口（城门方向），确保妖潮从最远道路口一路杀向城心
		farthest, pMap := bfsFarthest(goal, compSet)
		startPt = farthest
		parent = pMap
		// 此时 pMap 指向 goal，直接沿 parent 回溯即得 startPt -> goal
		rawPath := reconstructPathFromChildToRoot(startPt, goal, parent)
		return simplifyRoadWaypoints(rawPath, 24)
	}

	// 无地标时：标准双趟 BFS 找连通分量直径
	endA, _ := bfsFarthest(bestComp[0], compSet)
	endB, pMap := bfsFarthest(endA, compSet)
	rawPath := reconstructPathFromChildToRoot(endB, endA, pMap)
	return simplifyRoadWaypoints(rawPath, 24)
}

func bfsFarthest(root [2]int, compSet map[[2]int]bool) ([2]int, map[[2]int][2]int) {
	dist := map[[2]int]int{root: 0}
	parent := map[[2]int][2]int{root: root}
	queue := [][2]int{root}
	farthest := root
	maxDist := 0
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		cd := dist[cur]
		if cd > maxDist || (cd == maxDist && (cur[0] < farthest[0] || (cur[0] == farthest[0] && cur[1] < farthest[1]))) {
			maxDist = cd
			farthest = cur
		}
		for _, nb := range Neighbors4(cur[0], cur[1]) {
			if !compSet[nb] {
				continue
			}
			if _, seen := dist[nb]; !seen {
				dist[nb] = cd + 1
				parent[nb] = cur
				queue = append(queue, nb)
			}
		}
	}
	return farthest, parent
}

func reconstructPathFromChildToRoot(child, root [2]int, parent map[[2]int][2]int) [][2]int {
	out := make([][2]int, 0, 32)
	cur := child
	for step := 0; step < len(parent)+2; step++ {
		out = append(out, cur)
		if cur == root {
			break
		}
		next, ok := parent[cur]
		if !ok || next == cur {
			break
		}
		cur = next
	}
	return out
}

// simplifyRoadWaypoints 保留起点、终点与所有真实拐点，删除共线冗余格，保证弯道完全忠实于玩家城建布局
func simplifyRoadWaypoints(raw [][2]int, maxPoints int) []domain.Coord {
	if len(raw) == 0 {
		return nil
	}
	if len(raw) <= 2 {
		out := make([]domain.Coord, len(raw))
		for i, pt := range raw {
			out[i] = domain.Coord{X: pt[0], Y: pt[1]}
		}
		return out
	}
	corners := make([]domain.Coord, 0, len(raw))
	corners = append(corners, domain.Coord{X: raw[0][0], Y: raw[0][1]})
	for i := 1; i < len(raw)-1; i++ {
		dx1 := raw[i][0] - raw[i-1][0]
		dy1 := raw[i][1] - raw[i-1][1]
		dx2 := raw[i+1][0] - raw[i][0]
		dy2 := raw[i+1][1] - raw[i][1]
		if dx1 != dx2 || dy1 != dy2 {
			corners = append(corners, domain.Coord{X: raw[i][0], Y: raw[i][1]})
		}
	}
	last := raw[len(raw)-1]
	corners = append(corners, domain.Coord{X: last[0], Y: last[1]})

	if maxPoints >= 4 && len(corners) > maxPoints {
		trimmed := make([]domain.Coord, 0, maxPoints)
		trimmed = append(trimmed, corners[0])
		inner := maxPoints - 2
		for i := 1; i <= inner; i++ {
			idx := i * (len(corners) - 1) / (inner + 1)
			trimmed = append(trimmed, corners[idx])
		}
		trimmed = append(trimmed, corners[len(corners)-1])
		return trimmed
	}
	return corners
}

func defaultRoadCoords(w, h int) []domain.Coord {
	y := 10
	if h > 6 && y >= h-2 {
		y = h / 2
	}
	maxX := w - 4
	if maxX < 10 {
		maxX = 10
	}
	return []domain.Coord{
		{X: 2, Y: y},
		{X: 6, Y: y},
		{X: 10, Y: y},
		{X: maxX, Y: y},
		{X: 10, Y: y - 3},
	}
}

// ExtractDefenseLandmarks 提取城池内真实建造的电厂/水厂/城主府地标作为守城战场上的实体聚灵阵眼节点（最多 8 座，按坐标稳定排序）。
func ExtractDefenseLandmarks(buildings map[string]domain.BuildingInstance) []domain.BattleLandmarkNode {
	nodes := make([]domain.BattleLandmarkNode, 0, 8)
	for _, b := range buildings {
		id := strings.ToLower(strings.TrimSpace(b.AssetID))
		cx := b.X + b.W/2
		cy := b.Y + b.H/2
		switch id {
		case "xbld-c8", "xbld-c9":
			nodes = append(nodes, domain.BattleLandmarkNode{Kind: "power", X: cx, Y: cy, Label: "灵风电厂阵眼（邻近雷塔+20%伤）"})
		case "xbld-dc", "xbld-eb":
			nodes = append(nodes, domain.BattleLandmarkNode{Kind: "water", X: cx, Y: cy, Label: "玄水坊阵眼（邻近水塔缓速+35%）"})
		case "xbld-d0", "xbld-f3", "xbld-f5", "xbld-f8", "xbld-d6", "xbld-d3", "xbld-d1":
			nodes = append(nodes, domain.BattleLandmarkNode{Kind: "civic", X: cx, Y: cy, Label: "仙城地标阵眼（邻近火塔射程+0.6/伤+15%）"})
		}
	}
	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].Kind != nodes[j].Kind {
			return nodes[i].Kind < nodes[j].Kind
		}
		if nodes[i].X != nodes[j].X {
			return nodes[i].X < nodes[j].X
		}
		return nodes[i].Y < nodes[j].Y
	})
	if len(nodes) > 8 {
		nodes = nodes[:8]
	}
	return nodes
}

// ComputeProsperousStreetCount 计算城内「烟火旺街」邻接彩蛋户数：
// 任意住宅在曼哈顿距离 <= 2 内同时紧邻商肆与游园/林木即视为一户旺街，带来轻税收惊喜与报刊头版反馈。
func ComputeProsperousStreetCount(buildings map[string]domain.BuildingInstance) int {
	var res, com, park [][2]int
	for _, b := range buildings {
		id := strings.ToLower(strings.TrimSpace(b.AssetID))
		pt := [2]int{b.X, b.Y}
		switch id {
		case "xbld-70", "xbld-71", "xbld-72":
			res = append(res, pt)
		case "xbld-7c", "xbld-7d", "xbld-7e":
			com = append(com, pt)
		case "xbld-0d", "xbld-06", "xbld-07", "xbld-08":
			park = append(park, pt)
		}
	}
	if len(res) == 0 || len(com) == 0 || len(park) == 0 {
		return 0
	}
	count := 0
	for _, r := range res {
		nearCom := false
		for _, c := range com {
			if absInt(r[0]-c[0])+absInt(r[1]-c[1]) <= 2 {
				nearCom = true
				break
			}
		}
		if !nearCom {
			continue
		}
		nearPark := false
		for _, p := range park {
			if absInt(r[0]-p[0])+absInt(r[1]-p[1]) <= 2 {
				nearPark = true
				break
			}
		}
		if nearPark {
			count++
		}
	}
	return count
}

func isCivicLandmarkAsset(assetID string) bool {
	switch strings.ToLower(strings.TrimSpace(assetID)) {
	case "xbld-d0", "xbld-f3", "xbld-f5", "xbld-f8", "xbld-d6":
		return true
	default:
		return false
	}
}
