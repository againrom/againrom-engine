package rules

// Hire is one hire of the campaign as a script reads him. Men are those who
// can be hired now, of Full; a hire who is one man counts 1 while he can be.
type Hire struct {
	ID              int32
	Men, Full, Rest int32
	Open, Removed   bool
}

// HireAct is what the Act of BetweenMissions can do beside the others. A false
// answer is a refusal and changes nothing.
type HireAct interface {
	Hires() []Hire
	OpenHire(id int32, open bool) bool
	// ModifyHire keeps the men within none and the full number and answers
	// how many there are now.
	ModifyHire(id int32, amount int64) (int32, bool)
	// RemoveHire takes a hire out of the campaign for good.
	RemoveHire(id int32) bool
}
