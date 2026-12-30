package game

// firstFrameSource is the source a mission's first frame restores its
// application state from. Its parts are data it states: the application a
// mission file's state store gave at LOAD, or an original save's decoded
// document, which also states the current view, the explored plane over the
// opener's (readOriginalFog) and the animation clock. firstFrameSourceOf
// builds it.
type firstFrameSource struct {
	// loaded is the application read at LOAD with the import's source
	// bindings (the file state store row).
	loaded *fileApplication
	// document is the decoded document with its actor table; nil restores no
	// current view, explored plane or animation.
	document *SnapshotSAVDocument
}

// application is the saved application state with the runtime ID of each
// actor and structure its selection may name; nil is no first frame.
func (src *firstFrameSource) application(mw *mapWorld) (*fileApplication, error) {
	if src.document == nil {
		if src.loaded == nil || len(src.loaded.unstated) == 0 {
			return src.loaded, nil
		}
		held := *src.loaded
		held.raw.fill(held.unstated, mw.heldApplication(held.rows))
		return &held, nil
	}
	document := src.document.Document
	if document == nil {
		return nil, nil
	}
	origin := documentApplicationOrigin(document)
	return origin.withHeld(mw.heldApplication(origin.rows)).read(mw.world, func() (map[uint32]uint32, error) {
		return applicationActorIDs(document, src.document.Actors, mw.world)
	})
}

// firstFrame is the source's application state over the viewer's current
// state; nil where the source holds none.
func (src *firstFrameSource) firstFrame(mw *mapWorld) (*SnapshotApplicationState, error) {
	app, err := src.application(mw)
	if err != nil || app == nil {
		return nil, err
	}
	s, err := app.view(mw.view.SaveApplication())
	if err != nil {
		return nil, err
	}
	actions, err := src.actions()
	if err != nil {
		return nil, err
	}
	applyCurrentView(&s.View, app.raw, actions)
	s.Baseline = s.View
	return s, nil
}

// actions are the actions whose session states the view and the animation
// clock, nil where the source has none.
func (src *firstFrameSource) actions() (*currentActionData, error) {
	if src.document != nil {
		return readCurrentActions(src.document.Document)
	}
	if src.loaded == nil || src.loaded.session == nil {
		return nil, nil
	}
	return &currentActionData{Session: src.loaded.session}, nil
}
