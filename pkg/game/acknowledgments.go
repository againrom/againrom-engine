package game

const acknowledgmentKey = "Acknowledgement"

// Acknowledgments is on unless 0 is stored.
func (s OptionsStore) Acknowledgments() (bool, error) {
	return s.readSwitch(acknowledgmentKey, true)
}

func (f *FrontEnd) setAcknowledgments(on bool) error {
	if f.Options.Path != "" {
		if err := f.Options.fromKey().setSwitch(acknowledgmentKey, on); err != nil {
			return err
		}
	}
	f.speech.acknowledgmentsOff = !on
	return nil
}
