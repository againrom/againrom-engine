package game

// graphRow is what a campaign supplies the one graph layout: where the nodes
// and arrows come from. A campaign with a scenario bank lays its catalog
// towns and their inn rows; one without lays the mission chain from its first
// mission and follows each win.
type graphRow struct {
	catalog     []int // the towns laid first, in catalog order
	innRows     bool  // the towns' hand-outs include the campaign's offer rows
	chain       bool  // the first mission starts a chain and each win is followed
	destination bool  // a town node is a destination the editor can open
	standalone  bool  // a mod's graph needs no read of the install's missions
}

// graphRowOf is campaign c's graph row.
func graphRowOf(c Campaign) graphRow {
	if !c.Towns.hasBank() {
		return graphRow{chain: true}
	}
	return graphRow{catalog: c.Towns.catalog.IDs(), innRows: true, destination: true, standalone: true}
}
