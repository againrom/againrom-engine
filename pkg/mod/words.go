package mod

// takeWords gives each row the text its name key has in the strings of the mod
// r reads, the word the game shows; a row with no such text keeps none.
func takeWords[T any](r DataReader, rows []T, name func(*T) (key string, word *string)) error {
	look, err := r.text()
	if err != nil {
		return err
	}
	for i := range rows {
		key, word := name(&rows[i])
		*word, _ = look(key)
	}
	return nil
}

func readCreatures(r DataReader, d *Data, rel string, src []byte) error {
	at := len(d.Creatures.Creatures)
	if err := creatureKind.read(r, d, rel, src); err != nil {
		return err
	}
	return takeWords(r, d.Creatures.Creatures[at:], func(c *Creature) (string, *string) { return c.Name, &c.Word })
}

func readStructures(r DataReader, d *Data, rel string, src []byte) error {
	at := len(d.Structures.Structures)
	if err := structureKind.read(r, d, rel, src); err != nil {
		return err
	}
	return takeWords(r, d.Structures.Structures[at:], func(s *Structure) (string, *string) { return s.Name, &s.Word })
}
