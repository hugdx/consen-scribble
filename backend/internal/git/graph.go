package git

// Graph layout.
//
// EDGE CONVENTION (the frontend relies on this; types.go is unchanged).
// Every GraphRow is drawn in a cell of height H. The commit dot is at
// (x(row.Lane), H/2). Each GraphEdge is one of three kinds:
//
//   - pass-through: FromLane == ToLane >= 0. A vertical line (x(L),0)->(x(L),H)
//     for a lane that does not touch this commit.
//   - incoming (top half): ToLane == -1, FromLane = L. A line from
//     (x(L),0) down to the dot (x(row.Lane),H/2). L may equal row.Lane
//     (straight) or differ (lane converging into the dot).
//   - outgoing (bottom half): FromLane == -1, ToLane = L. A line from the dot
//     (x(row.Lane),H/2) down to (x(L),H): towards the first parent
//     (L == row.Lane) or to another parent's lane.
//
// Edge.Color is the lane colour (palette index) of the line.
// GraphRow.Lanes is the number of lane columns needed (max lane index + 1).

// laneSlot is one active lane: the hash it expects next ("" = free).
type laneSlot struct {
	hash  string
	color int
}

// GraphState carries active lanes between pages so page N+1 continues page N.
type GraphState struct {
	lanes     []laneSlot
	nextColor int
	// Rows is the number of commits laid out so far; a page request with
	// Skip != Rows must rebuild the state instead of continuing it.
	Rows int
}

func (s *GraphState) freeLane() int {
	for i, l := range s.lanes {
		if l.hash == "" {
			return i
		}
	}
	s.lanes = append(s.lanes, laneSlot{})
	return len(s.lanes) - 1
}

func (s *GraphState) newColor() int {
	c := s.nextColor
	s.nextColor++
	return c
}

func (s *GraphState) trim() {
	for len(s.lanes) > 0 && s.lanes[len(s.lanes)-1].hash == "" {
		s.lanes = s.lanes[:len(s.lanes)-1]
	}
}

// LayoutGraph computes lanes for commits (in log order, children before
// parents). state may be nil for a fresh layout; otherwise it is updated so
// the next page can continue where this one ended.
func LayoutGraph(commits []Commit, state *GraphState) []GraphRow {
	if state == nil {
		state = &GraphState{}
	}
	rows := make([]GraphRow, 0, len(commits))
	for _, c := range commits {
		var matches []int
		for i, l := range state.lanes {
			if l.hash == c.Hash {
				matches = append(matches, i)
			}
		}
		edges := []GraphEdge{}
		var lane, color int
		if len(matches) == 0 {
			lane = state.freeLane()
			color = state.newColor()
		} else {
			lane = matches[0]
			color = state.lanes[lane].color
			for _, m := range matches {
				edges = append(edges, GraphEdge{FromLane: m, ToLane: -1, Color: state.lanes[m].color})
			}
		}
		// pass-through lanes (those not expecting this commit)
		for i, l := range state.lanes {
			if l.hash != "" && l.hash != c.Hash {
				edges = append(edges, GraphEdge{FromLane: i, ToLane: i, Color: l.color})
			}
		}
		// free all lanes that expected this commit
		for _, m := range matches {
			state.lanes[m] = laneSlot{}
		}
		for lane >= len(state.lanes) {
			state.lanes = append(state.lanes, laneSlot{})
		}
		// parents
		for pi, p := range c.Parents {
			if pi == 0 {
				state.lanes[lane] = laneSlot{hash: p, color: color}
				edges = append(edges, GraphEdge{FromLane: -1, ToLane: lane, Color: color})
				continue
			}
			existing := -1
			for i, l := range state.lanes {
				if l.hash == p {
					existing = i
					break
				}
			}
			if existing >= 0 {
				edges = append(edges, GraphEdge{FromLane: -1, ToLane: existing, Color: state.lanes[existing].color})
				continue
			}
			nl := state.freeLane()
			nc := state.newColor()
			state.lanes[nl] = laneSlot{hash: p, color: nc}
			edges = append(edges, GraphEdge{FromLane: -1, ToLane: nl, Color: nc})
		}
		n := lane + 1
		for _, e := range edges {
			if e.FromLane+1 > n {
				n = e.FromLane + 1
			}
			if e.ToLane+1 > n {
				n = e.ToLane + 1
			}
		}
		state.trim()
		rows = append(rows, GraphRow{Commit: c, Lane: lane, Color: color, Edges: edges, Lanes: n})
		state.Rows++
	}
	return rows
}

// LinearRows lays commits out in a single lane without edges (used for
// filtered history, where parent links are not contiguous).
func LinearRows(commits []Commit) []GraphRow {
	rows := make([]GraphRow, 0, len(commits))
	for _, c := range commits {
		rows = append(rows, GraphRow{Commit: c, Edges: []GraphEdge{}, Lanes: 1})
	}
	return rows
}
