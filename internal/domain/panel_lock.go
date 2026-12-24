package domain

// needsUnlock tells whether an action has to wait until the user has shown
// who they are. Locking a pinboard is one of them, so that nobody locks what
// this computer could not unlock.
func (s PanelState) needsUnlock(action PanelAction) bool {
	if s.Unlocked {
		return false
	}
	switch a := action.(type) {
	case ActionUnlock:
		return true
	case ActionLockPinboard:
		_, ok := findPinboard(s.Pinboards, a.ID)
		return ok && !s.isLocked(a.ID)
	case ActionRemovePinboardLock:
		return s.isLocked(a.ID)
	case ActionBeginRenamePinboard:
		return s.isLocked(a.ID)
	case ActionBeginDeletePinboard:
		return s.isLocked(a.ID)
	case ActionPasteSelected, ActionBeginPreview, ActionBeginCreateText:
		return s.HidesPinboard()
	default:
		return false
	}
}

func reduceUnlocked(state PanelState, cfg PanelConfig, nowMs int64) (PanelState, []PanelEffect) {
	waiting := state.AfterUnlock
	state.AfterUnlock = nil
	wasHidden := state.HidesPinboard()
	state.Unlocked = true
	var effects []PanelEffect
	if waiting != nil {
		state, effects = ReducePanel(state, waiting, cfg, nowMs)
	}
	if wasHidden {
		effects = append(effects, EffectQueryClips{})
	}
	return state, effects
}

// reduceLockNow hides the locked pinboards again, with everything on screen
// that came from them.
func reduceLockNow(state PanelState) (PanelState, []PanelEffect) {
	if !state.Unlocked {
		return state, nil
	}
	state.Unlocked = false
	state.AfterUnlock = nil
	var effects []PanelEffect
	if target := state.Modal.TargetPinboardID; state.HidesPinboard() || target != nil && state.isLocked(*target) {
		state, effects = closeModalSaving(state)
	}
	return showPinboard(state, state.ActivePinboardID), append(effects, EffectQueryClips{})
}

func reduceLockPinboard(state PanelState, id PinboardID) (PanelState, []PanelEffect) {
	pb, ok := findPinboard(state.Pinboards, id)
	if !ok || pb.Locked {
		return state, nil
	}
	state.Pinboards = setPinboardLocked(state.Pinboards, id, true)
	state, effects := reduceLockNow(state)
	return state, append(effects, EffectSetPinboardLocked{ID: id, Name: pb.Name, Locked: true})
}

func reduceRemovePinboardLock(state PanelState, id PinboardID) (PanelState, []PanelEffect) {
	pb, ok := findPinboard(state.Pinboards, id)
	if !ok || !pb.Locked {
		return state, nil
	}
	state.Pinboards = setPinboardLocked(state.Pinboards, id, false)
	return state, []PanelEffect{EffectSetPinboardLocked{ID: id, Name: pb.Name, Locked: false}}
}

func setPinboardLocked(pinboards []Pinboard, id PinboardID, locked bool) []Pinboard {
	out := cloneSlice(pinboards)
	for i := range out {
		if out[i].ID == id {
			out[i].Locked = locked
		}
	}
	return out
}

func reduceConfirmPin(state PanelState, move bool) (PanelState, []PanelEffect) {
	modal := state.Modal
	if modal.Kind != ModalPinToLocked {
		return state, nil
	}
	state.Modal = ModalState{}
	return state, []PanelEffect{EffectPinItems{
		PinboardID: *modal.TargetPinboardID,
		ItemIDs:    modal.ClipIDs,
		Move:       move,
	}}
}

// showPinboard makes a pinboard the active one. No clip stays on screen if
// it is locked.
func showPinboard(state PanelState, id *PinboardID) PanelState {
	state.ActivePinboardID = id
	if state.HidesPinboard() {
		state.Items = nil
		state.SelectedIDs = nil
		state.FocusedIndex = -1
		state.AnchorIndex = -1
	}
	return state
}
