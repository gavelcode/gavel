package percent

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

const (
	scale     = 100
	tenth     = 10
	tolerance = 1e-9
)

func Of(part, whole int) float64 {
	if whole == 0 {
		return 0
	}
	return float64(part*scale) / float64(whole)
}

func Text(value float64) string {
	floored := math.Floor(value*tenth+tolerance) / tenth
	if floored == 0 {
		floored = 0
	}
	return fmt.Sprintf("%.1f%%", floored)
}

func Exact(value float64) string {
	written := strconv.FormatFloat(value, 'f', -1, 64)
	if !strings.Contains(written, ".") {
		written += ".0"
	}
	return written + "%"
}
