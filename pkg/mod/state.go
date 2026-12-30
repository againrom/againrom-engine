package mod

func LoadState(dir string, api int) ([]Setting, error) {
	return loadDeclarations(dir, StateName, api)
}
