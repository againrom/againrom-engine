package game

import (
	"fmt"
	"image"
	"slices"
)

// worldMapNodeGraph is the route-topology graph read from `PathMap.bmp`
// (`TOWN-116`, High): the mask is 640x480 indexed; index 1 is corridor,
// index 2 is a graph node, every other sampled value is impassable. The
// shipped mask holds 81 node pixels, and every registry `MapPoint` lands
// exactly on one of them.
type worldMapNodeGraph struct {
	nodes []image.Point
	index map[image.Point]int
	edges [][]worldMapEdge
}

// worldMapEdge is one road from a node to another. Points is the whole stored
// list in travel order: both node pixels, the corridor pixels and those a dead
// walk left in front of them (`TOWN-802`).
type worldMapEdge struct {
	to     int
	points []image.Point
}

// worldMapDirs is the order a walk tries its neighbours: x outer, y inner.
var worldMapDirs = [8]image.Point{
	{X: -1, Y: -1}, {X: -1}, {X: -1, Y: 1}, {Y: -1},
	{Y: 1}, {X: 1, Y: -1}, {X: 1}, {X: 1, Y: 1},
}

// buildWorldMapNodeGraph walks the roads of a decoded mask as the original
// does (`UNIT-733`, `TOWN-802`). Nodes are numbered x first. A walk takes the
// first neighbour that is another node or an unmarked corridor pixel and never
// goes back; marks stay for the whole build. A walk that ends on a node with
// no road from this one stores the list both ways and empties it; any other
// walk keeps its pixels for the next. A walk passes a node beside its start
// that has a road already, and one that adds nothing ends the node; the
// original repeats both without end. No node, no graph.
func buildWorldMapNodeGraph(mask *image.Paletted) *worldMapNodeGraph {
	if mask == nil {
		return nil
	}
	b := mask.Bounds()
	g := &worldMapNodeGraph{index: make(map[image.Point]int)}
	for x := b.Min.X; x < b.Max.X; x++ {
		for y := b.Min.Y; y < b.Max.Y; y++ {
			if mask.ColorIndexAt(x, y) == 2 {
				p := image.Pt(x, y)
				g.index[p] = len(g.nodes)
				g.nodes = append(g.nodes, p)
			}
		}
	}
	if len(g.nodes) == 0 {
		return nil
	}
	g.edges = make([][]worldMapEdge, len(g.nodes))
	marked := make(map[image.Point]bool)
	stored := make(map[[2]int]bool)
	for id, src := range g.nodes {
		joined := func(p image.Point) bool { return stored[[2]int{id, g.index[p]}] }
		list := []image.Point{src}
		for {
			before := len(list)
			list = walkWorldMapRoad(mask, marked, src, list, joined)
			if len(list) == before {
				break
			}
			to, node := g.index[list[len(list)-1]]
			if node && !stored[[2]int{id, to}] {
				stored[[2]int{id, to}], stored[[2]int{to, id}] = true, true
				back := slices.Clone(list)
				slices.Reverse(back)
				g.edges[id] = append(g.edges[id], worldMapEdge{to: to, points: list})
				g.edges[to] = append(g.edges[to], worldMapEdge{to: id, points: back})
				list = []image.Point{src}
			}
		}
	}
	return g
}

// walkWorldMapRoad appends one walk from src to list (`UNIT-733`).
func walkWorldMapRoad(mask *image.Paletted, marked map[image.Point]bool, src image.Point, list []image.Point, joined func(image.Point) bool) []image.Point {
	p := src
next:
	for {
		for _, d := range worldMapDirs {
			q := p.Add(d)
			if !q.In(mask.Bounds()) {
				continue
			}
			switch mask.ColorIndexAt(q.X, q.Y) {
			case 1:
				if !marked[q] {
					marked[q] = true
					list = append(list, q)
					p = q
					continue next
				}
			case 2:
				if q != src && (p != src || !joined(q)) {
					return append(list, q)
				}
			}
		}
		return list
	}
}

// Route returns the pixel list from start to end: the node chain of least
// summed list length, its lists one after another, so a node two roads share
// stands twice (`TOWN-119`, `TOWN-802`). ok is false when either point is not
// a graph node or no chain connects them (DIV-129); no shipped registry
// MapPoint is off a node (`TOWN-116`).
func (g *worldMapNodeGraph) Route(start, end image.Point) (path []image.Point, ok bool) {
	if g == nil {
		return nil, false
	}
	s, sok := g.index[start]
	e, eok := g.index[end]
	if !sok || !eok {
		return nil, false
	}
	if s == e {
		return []image.Point{g.nodes[s]}, true
	}
	chain, ok := g.chain(s, e, shippedSegmentWeight)
	if !ok {
		return nil, false
	}
	var out []image.Point
	for k := 1; k < len(chain); k++ {
		for _, edge := range g.edges[chain[k-1]] {
			if edge.to == chain[k] {
				out = append(out, edge.points...)
				break
			}
		}
	}
	return out, true
}

// worldMapGraphDigest reports the shipped route graph's own corpus counts:
// mask pixels by class, nodes, directed edges and whether any (source,
// destination) pair repeats, connectivity, and how many registry MapPoints
// land on a node. The numbers a story's closure quotes for this graph come
// from here, so they are reproducible by a committed command
// (`cmd/worldmapcheck`) rather than by a probe written once and deleted.
func worldMapGraphDigest(mask *image.Paletted, points []image.Point) string {
	if mask == nil {
		return "world map graph: no path mask"
	}
	corridor, node, impassable := 0, 0, 0
	b := mask.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			switch mask.ColorIndexAt(x, y) {
			case 1:
				corridor++
			case 2:
				node++
			default:
				impassable++
			}
		}
	}
	g := buildWorldMapNodeGraph(mask)
	if g == nil {
		return fmt.Sprintf("world map graph: %d corridor, %d node, %d impassable pixel(s); no graph", corridor, node, impassable)
	}
	edges, collisions := 0, 0
	for _, list := range g.edges {
		seen := make(map[int]bool, len(list))
		for _, e := range list {
			edges++
			if seen[e.to] {
				collisions++
			}
			seen[e.to] = true
		}
	}
	// Breadth-first reachability from node 0, over the directed edges.
	reached := make([]bool, len(g.nodes))
	reached[0] = true
	queue := []int{0}
	count := 1
	for len(queue) > 0 {
		u := queue[0]
		queue = queue[1:]
		for _, e := range g.edges[u] {
			if !reached[e.to] {
				reached[e.to] = true
				count++
				queue = append(queue, e.to)
			}
		}
	}
	onNode := 0
	for _, p := range points {
		if _, ok := g.index[p]; ok {
			onNode++
		}
	}
	return fmt.Sprintf("world map graph: %d corridor, %d node, %d impassable pixel(s); %d node(s), %d directed edge(s), %d duplicate edge(s); %d of %d node(s) reachable from node 0; %d of %d MapPoint(s) on a node",
		corridor, node, impassable, len(g.nodes), edges, collisions, count, len(g.nodes), onNode, len(points))
}

// shippedSegmentWeight is the per-segment cost: the list's point count, both
// end nodes included (`TOWN-802`).
func shippedSegmentWeight(points int) int { return points }

// hopWeight charges one per segment traversed regardless of its length.
func hopWeight(int) int { return 1 }

// chain returns the node chain from s to e of least accumulated weight, and
// whether one exists. Of equal chains it takes the one with the lower node
// index at the first difference (`TOWN-142`, `TOWN-144`). Route and
// worldMapCriterionDigest share it, so the digest measures the production
// search.
func (g *worldMapNodeGraph) chain(s, e int, weight func(points int) int) ([]int, bool) {
	const inf = int(^uint(0) >> 1)
	rest := make([]int, len(g.nodes)) // weight left to e; roads run both ways
	visited := make([]bool, len(g.nodes))
	for i := range rest {
		rest[i] = inf
	}
	rest[e] = 0
	for {
		u, best := -1, inf
		for i, d := range rest {
			if !visited[i] && d < best {
				u, best = i, d
			}
		}
		if u == -1 || u == s {
			break
		}
		visited[u] = true
		for _, edge := range g.edges[u] {
			if alt := rest[u] + weight(len(edge.points)); alt < rest[edge.to] {
				rest[edge.to] = alt
			}
		}
	}
	if rest[s] == inf {
		return nil, false
	}
	chain := []int{s}
	for u := s; u != e; {
		next := len(g.nodes)
		for _, edge := range g.edges[u] {
			if edge.to < next && rest[edge.to] == rest[u]-weight(len(edge.points)) {
				next = edge.to
			}
		}
		u = next
		chain = append(chain, u)
	}
	return chain, true
}

// worldMapCriterionDigest reports how many shipped MapPoint pairs the search
// routes differently from a one-per-segment search.
func worldMapCriterionDigest(mask *image.Paletted, points []image.Point) string {
	g := buildWorldMapNodeGraph(mask)
	if g == nil {
		return "world map criterion: no graph"
	}
	var idx []int
	for _, p := range points {
		if i, ok := g.index[p]; ok {
			idx = append(idx, i)
		}
	}
	same := func(a, b []int) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i] != b[i] {
				return false
			}
		}
		return true
	}
	ordered, pairs, unordered := 0, 0, map[[2]int]bool{}
	for i := range idx {
		for j := range idx {
			if i == j {
				continue
			}
			pairs++
			byLength, lok := g.chain(idx[i], idx[j], shippedSegmentWeight)
			byHops, hok := g.chain(idx[i], idx[j], hopWeight)
			if !lok || !hok {
				continue
			}
			if !same(byLength, byHops) {
				ordered++
				k := [2]int{idx[i], idx[j]}
				if k[0] > k[1] {
					k[0], k[1] = k[1], k[0]
				}
				unordered[k] = true
			}
		}
	}
	return fmt.Sprintf("world map criterion: %d MapPoint(s) on nodes, %d ordered pair(s); accumulated segment length and one-per-segment select different chains for %d ordered pair(s), %d unordered",
		len(idx), pairs, ordered, len(unordered))
}
