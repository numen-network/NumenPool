package numen

import "math"

// blockLuck returns inverse measured effort in percent, or nil for unknown/invalid work.
func blockLuck(effort float64) *float64 {
	if effort <= 0 || math.IsNaN(effort) || math.IsInf(effort, 0) {
		return nil
	}
	luck := 10000 / effort
	if math.IsInf(luck, 0) || luck <= 0 {
		return nil
	}
	return &luck
}
