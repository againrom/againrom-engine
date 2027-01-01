package rules

// Hire is one hire of the campaign as a script reads him. Men are those who
// can be hired now, of Full; a hire who is one man counts 1 while he can be.
// Level is what the next man is built at, 0 for a hire without levels, and
// Price the gold of all Men.
type Hire struct {
	ID              int32
	Men, Full, Rest int32
	Level, Price    int32
	Open, Removed   bool
}

// HireAct is what the Act of BetweenMissions can do beside the others. A false
// answer is a refusal and changes nothing.
type HireAct interface {
	Hires() []Hire
	// SetHire opens or closes a hire, nil for neither, and gives him level,
	// 0 for none. known is false when the game has no row of that level for him;
	// then nothing changes.
	SetHire(id int32, open *bool, level int32) (ok, known bool)
	// ModifyHire keeps the men within none and the full number and answers
	// how many there are now.
	ModifyHire(id int32, amount int64) (int32, bool)
	// RemoveHire takes a hire out of the campaign for good.
	RemoveHire(id int32) bool
}
