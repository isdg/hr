package timeline

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// lineChart draws values, a column each, as height rows scaled to their
// largest under right-aligned axis labels, then the bottom axis: plc's
// line_chart_with, joined by ● ─ │ ╭ ╮ ╰ ╯.
func lineChart(values []int, height int) []string {
	if len(values) == 0 || height < 2 {
		return nil
	}
	top := max(slices.Max(values), 1)
	span := height - 1
	rows := make([]int, len(values))
	for i, v := range values {
		rows[i] = int(int64(top-min(max(v, 0), top)) * int64(span) /
			int64(top))
	}
	grid := make([][]rune, height)
	for r := range grid {
		grid[r] = []rune(strings.Repeat(" ", len(values)))
	}
	grid[rows[0]][0] = '●'
	for i := 1; i < len(values); i++ {
		r, prev := rows[i], rows[i-1]
		switch {
		case prev == r:
			grid[r][i] = '─'
		case prev < r:
			grid[prev][i] = '╮'
			for k := prev + 1; k < r; k++ {
				grid[k][i] = '│'
			}
			grid[r][i] = '╰'
		default:
			grid[prev][i] = '╯'
			for k := r + 1; k < prev; k++ {
				grid[k][i] = '│'
			}
			grid[r][i] = '╭'
		}
	}
	lines := make([]string, 0, height+1)
	for r, row := range grid {
		label := int64(top) * int64(span-r) / int64(span)
		sep := '┤'
		if r == 0 {
			sep = '┼'
		}
		lines = append(lines, fmt.Sprintf("%9s %c%s",
			strconv.FormatInt(label, 10), sep, string(row)))
	}
	return append(lines, fmt.Sprintf("%9s └%s", "0",
		strings.Repeat("─", len(values))))
}
