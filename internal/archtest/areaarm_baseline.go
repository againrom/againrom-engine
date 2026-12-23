package archtest

// CommittedAreaArmSites is each production file's arm site count. A fall
// lowers its row in the same commit; the live test logs measured rows.
var CommittedAreaArmSites = Ratchet{What: "arm sites", Record: "CommittedAreaArmSites",
	Instead: "an area arm's property belongs in a row of " + AreaArmTableFile}
