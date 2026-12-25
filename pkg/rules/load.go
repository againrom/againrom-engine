package rules

// A pack that weighs carriedWhole or more puts the load at carriedLoad.
const (
	carriedWhole int32 = 64000
	carriedLoad  int32 = 32000
)

// CarriedLoad is an actor's load: what he wears counts in full and what he
// carries counts half, truncated toward zero, up to a pack of 64000, from
// which the load is 32000 (ITEM-LOAD-005). The sum is whole where the original
// keeps a word of it (SAV-793), and a worn set heavier than 32000 still counts
// under a full pack (DIV-7560). Negative weights add as they are.
func CarriedLoad(worn, pack int32) int32 {
	if pack >= carriedWhole {
		return max(worn, carriedLoad)
	}
	return worn + pack/2
}
