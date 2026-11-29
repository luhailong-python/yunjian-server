package sim

import "strings"

// 四邻接位掩码（与 OpenSC2K 路网/电网/地下管网命名 L/R/T/B 对应）：
// BitL = (x-1, y), BitR = (x+1, y), BitT = (x, y-1), BitB = (x, y+1)
const (
	BitL = 1 << 0
	BitR = 1 << 1
	BitT = 1 << 2
	BitB = 1 << 3
)

func IsRoadAsset(assetID string) bool {
	switch strings.ToLower(assetID) {
	case "xbld-1d", "xbld-1e", "xbld-23", "xbld-24", "xbld-25", "xbld-26",
		"xbld-27", "xbld-28", "xbld-29", "xbld-2a", "xbld-2b":
		return true
	}
	return false
}

func IsPowerLineAsset(assetID string) bool {
	switch strings.ToLower(assetID) {
	case "xbld-0e", "xbld-0f", "xbld-14", "xbld-15", "xbld-16", "xbld-17",
		"xbld-18", "xbld-19", "xbld-1a", "xbld-1b", "xbld-1c":
		return true
	}
	return false
}

func IsPipeAsset(assetID string) bool {
	switch strings.ToLower(assetID) {
	case "xund-10", "xund-11", "xund-16", "xund-17", "xund-18", "xund-19",
		"xund-1a", "xund-1b", "xund-1c", "xund-1d", "xund-1e":
		return true
	}
	return false
}

// ResolveRoadAsset 根据四向邻接位掩码返回精确的道路美术 ID（直线/弯道/T字/十字）
func ResolveRoadAsset(mask int) string {
	switch mask {
	case BitL | BitR | BitT | BitB:
		return "xbld-2b" // CROSSROADS
	case BitR | BitT | BitB:
		return "xbld-27" // JUNCTION_1 (RTB)
	case BitL | BitB | BitR:
		return "xbld-28" // JUNCTION_2 (LBR)
	case BitT | BitL | BitB:
		return "xbld-29" // JUNCTION_3 (TLB)
	case BitL | BitT | BitR:
		return "xbld-2a" // JUNCTION_4 (LTR)
	case BitB | BitR:
		return "xbld-23" // CURVE_1 (BR)
	case BitB | BitL:
		return "xbld-24" // CURVE_2 (BL)
	case BitT | BitL:
		return "xbld-25" // CURVE_3 (TL)
	case BitT | BitR:
		return "xbld-26" // CURVE_4 (TR)
	case BitT, BitB, BitT | BitB:
		return "xbld-1e" // STRAIGHT_2 (TB)
	default:
		return "xbld-1d" // STRAIGHT_1 (LR)
	}
}

// ResolvePowerLineAsset 根据四向邻接位掩码返回精确的输电线美术 ID
func ResolvePowerLineAsset(mask int) string {
	switch mask {
	case BitL | BitR | BitT | BitB:
		return "xbld-1c" // POWER_LINE_CROSSROADS
	case BitR | BitT | BitB:
		return "xbld-18" // JUNCTION_1
	case BitL | BitB | BitR:
		return "xbld-19" // JUNCTION_2
	case BitT | BitL | BitB:
		return "xbld-1a" // JUNCTION_3
	case BitL | BitT | BitR:
		return "xbld-1b" // JUNCTION_4
	case BitB | BitR:
		return "xbld-14" // CURVE_1
	case BitB | BitL:
		return "xbld-15" // CURVE_2
	case BitT | BitL:
		return "xbld-16" // CURVE_3
	case BitT | BitR:
		return "xbld-17" // CURVE_4
	case BitT, BitB, BitT | BitB:
		return "xbld-0f" // STRAIGHT_2 (TB)
	default:
		return "xbld-0e" // STRAIGHT_1 (LR)
	}
}

// ResolvePipeAsset 根据四向邻接位掩码返回精确的地下供水管美术 ID
func ResolvePipeAsset(mask int) string {
	switch mask {
	case BitL | BitR | BitT | BitB:
		return "xund-1e" // PIPE_LTBR
	case BitR | BitT | BitB:
		return "xund-1a" // PIPE_RTB
	case BitL | BitB | BitR:
		return "xund-1b" // PIPE_LBR
	case BitT | BitL | BitB:
		return "xund-1c" // PIPE_TLB
	case BitL | BitT | BitR:
		return "xund-1d" // PIPE_LTR
	case BitB | BitR:
		return "xund-16" // PIPE_BR
	case BitB | BitL:
		return "xund-17" // PIPE_BL
	case BitT | BitL:
		return "xund-18" // PIPE_TL
	case BitT | BitR:
		return "xund-19" // PIPE_TR
	case BitT, BitB, BitT | BitB:
		return "xund-11" // PIPE_TB
	default:
		return "xund-10" // PIPE_LR
	}
}

func Neighbors4(x, y int) [4][2]int {
	return [4][2]int{
		{x - 1, y}, // L
		{x + 1, y}, // R
		{x, y - 1}, // T
		{x, y + 1}, // B
	}
}
