package track

import (
	"fmt"
	"math"
)

func Hungarian(cost [][]float64) []int {
	n := len(cost)
	res := make([]int, n)
	for i := range res {
		res[i] = -1
	}
	if n == 0 || len(cost[0]) == 0 {
		return res
	}
	m := len(cost[0])
	for _, row := range cost {
		if len(row) != m {

			panic(fmt.Sprintf("track.Hungarian: непрямокутна матриця (%d vs %d стовпців)", len(row), m))
		}
	}
	if n > m {
		t := make([][]float64, m)
		for j := range t {
			t[j] = make([]float64, n)
			for i := 0; i < n; i++ {
				t[j][i] = cost[i][j]
			}
		}
		for j, i := range Hungarian(t) {
			if i >= 0 {
				res[i] = j
			}
		}
		return res
	}
	inf := math.Inf(1)
	u, v := make([]float64, n+1), make([]float64, m+1)
	p, way := make([]int, m+1), make([]int, m+1)
	for i := 1; i <= n; i++ {
		p[0] = i
		j0 := 0
		minv := make([]float64, m+1)
		used := make([]bool, m+1)
		for j := range minv {
			minv[j] = inf
		}
		for {
			used[j0] = true
			i0, delta, j1 := p[j0], inf, 0
			for j := 1; j <= m; j++ {
				if used[j] {
					continue
				}
				if cur := cost[i0-1][j-1] - u[i0] - v[j]; cur < minv[j] {
					minv[j], way[j] = cur, j0
				}
				if minv[j] < delta {
					delta, j1 = minv[j], j
				}
			}
			if j1 == 0 {

				panic("track.Hungarian: внутрішня невідповідність індексів (NaN у матриці вартості?)")
			}
			for j := 0; j <= m; j++ {
				if used[j] {
					u[p[j]] += delta
					v[j] -= delta
				} else {
					minv[j] -= delta
				}
			}
			j0 = j1
			if p[j0] == 0 {
				break
			}
		}
		for j0 != 0 {
			j1 := way[j0]
			p[j0] = p[j1]
			j0 = j1
		}
	}
	for j := 1; j <= m; j++ {
		if p[j] != 0 {
			res[p[j]-1] = j - 1
		}
	}
	return res
}
