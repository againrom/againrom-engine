package game

import (
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/databin"
	"againrom/pkg/sim"
)

// A Shop on the map may draw a thing nothing on the map holds. Bought, it
// raises the hero's load by half its weight at once, as any carried thing does.
func TestMapShopGoodsWeighWhenBought(t *testing.T) {
	const weight = 40
	scale, ward := eqScaleRow(1, 1, 1), eqShieldRow("Ward", 7, 3)
	scale.Doubles[3], ward.Params[3] = 1, weight
	rows, err := databin.Parse(synth.DataBin{Rows: [synth.DataBinCollections][]synth.DataBinRow{
		synth.DataBinShapes: {scale}, synth.DataBinMaterials: {scale}, synth.DataBinShields: {ward}}}.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	table := eqDefsTable(t)
	table.Shapes, table.Materials = rows.Collection(databin.Shapes), rows.Collection(databin.Materials)
	table.Shields = rows.Collection(databin.Shields)
	for _, c := range visitCases() {
		t.Run(c.name, func(t *testing.T) {
			f, _, _, id, _ := returnSession(t, c)
			mw := f.live
			goods := sim.ItemStack{ItemInstance: sim.PlainItem(eqShieldCode), Count: 2}
			mw.stockMapShop(mw.world.Structures()[0].ID, table, [sim.ShopShelves][]sim.ItemStack{{goods}})
			before := returnHeroEntity(t, f, id)
			held, _ := mw.world.ContainerWeight(id)
			if !mw.world.TradeCarried(id, nil, []sim.ItemStack{goods}, 0) {
				t.Fatal("the deal was refused")
			}
			want := before.Load + (held+2*weight)/2 - held/2
			if got := returnHeroEntity(t, f, id).Load; got != want {
				t.Fatalf("load %d after the buy, want %d", got, want)
			}
		})
	}
}
