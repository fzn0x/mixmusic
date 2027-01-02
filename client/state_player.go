package main

import (
	"github.com/egoist/mygo/ui"
)

// statePlayer is the shell's state of the player bar, now playing and the queue, which the files of that
// area keep: a field here is the shell's (s.field). What the window shows
// that changes is a *ui.Signal, or a value a signal derives.
type statePlayer struct {
	// seekDraft is where the seek bars show the track, in seconds: the
	// position as it plays, and where the user drags a bar, which every bar
	// shows (seekSig).
	seekDraft *ui.Signal[float64]
	// loopTick counts the changes of the loop's handle the user drags, which
	// the seek bars repaint for (loopTicks).
	loopTick *ui.Signal[int]
	// commentsN backs commentsVer.
	commentsN *ui.Signal[int]
	// trackInfoID backs trackInfoSubject.
	trackInfoID *ui.Signal[string]
	// qualityOpenSig backs qualityOpen.
	qualityOpenSig *ui.Signal[bool]
	// soloistGuideSig backs soloistGuideOpen (soloistguide.go), which
	// soloistGuideFrom opened, whose steps' headings are soloistGuideHeads.
	soloistGuideSig   *ui.Signal[bool]
	soloistGuideFrom  badgeFrom
	soloistGuideHeads [4]ui.Element
	// soloistGuidePair is the guide's button of the pairing, connect or
	// cancel.
	soloistGuidePair ui.Element
	// qualityFrom is the badge that opened it, which has the focus back as it
	// closes (qualitybadge.go).
	qualityFrom badgeFrom
	// failureID backs failureSubject.
	failureID *ui.Signal[int]
	// identifyOpenSig and identifyCardSig back identifyOpen and identifyCard.
	identifyOpenSig  *ui.Signal[bool]
	identifyCardSig  *ui.Signal[string]
	identifyQuerySig *ui.Signal[string]
	identifyClearSig *ui.Signal[bool]
}

// seekSig is the signal of the seek bars' value, made as the first bar is.
func (s *shell) seekSig() *ui.Signal[float64] {
	if s.seekDraft == nil {
		s.seekDraft = ui.NewSignal(s.pos.Peek().Seconds())
	}
	return s.seekDraft
}

// loopTicks is the signal that counts the changes of the loop the seek
// bars show, so that they paint it again: Get it in an Effect that
// repaints a bar.
func (s *shell) loopTicks() *ui.Signal[int] {
	if s.loopTick == nil {
		s.loopTick = ui.NewSignal(0)
	}
	return s.loopTick
}

// commentsTick counts what was read of the comments, and what they do
// (comments.go).
func (s *shell) commentsVer() *ui.Signal[int] {
	if s.commentsN == nil {
		s.commentsN = ui.NewSignal(0)
	}
	return s.commentsN
}

// trackInfoSubject is the ID of the track whose Track info shows, "" for
// none (trackinfo.go).
func (s *shell) trackInfoSubject() *ui.Signal[string] {
	if s.trackInfoID == nil {
		s.trackInfoID = ui.NewSignal("")
	}
	return s.trackInfoID
}

// qualityOpen is whether the Audio quality sheet shows (qualitysheet.go).
func (s *shell) qualityOpen() *ui.Signal[bool] {
	if s.qualityOpenSig == nil {
		s.qualityOpenSig = ui.NewSignal(false)
	}
	return s.qualityOpenSig
}

// failureSubject is the ID of the failure whose details show, 0 for none
// (playbackerrors.go).
func (s *shell) failureSubject() *ui.Signal[int] {
	if s.failureID == nil {
		s.failureID = ui.NewSignal(0)
	}
	return s.failureID
}

// identifyOpen is whether song recognition's sheet shows, and identifyCard
// the ID of the song whose card shows over the window, "" for none
// (identify.go).
func (s *shell) identifyOpen() *ui.Signal[bool] {
	if s.identifyOpenSig == nil {
		s.identifyOpenSig = ui.NewSignal(false)
	}
	return s.identifyOpenSig
}

func (s *shell) identifyCard() *ui.Signal[string] {
	if s.identifyCardSig == nil {
		s.identifyCardSig = ui.NewSignal("")
	}
	return s.identifyCardSig
}

// identifyQuery is the search of Library › Identified, and identifyClearing
// whether Clear asks (identify_history.go): they outlive the tab's remakes.
func (s *shell) identifyQuery() *ui.Signal[string] {
	if s.identifyQuerySig == nil {
		s.identifyQuerySig = ui.NewSignal("")
	}
	return s.identifyQuerySig
}

func (s *shell) identifyClearing() *ui.Signal[bool] {
	if s.identifyClearSig == nil {
		s.identifyClearSig = ui.NewSignal(false)
	}
	return s.identifyClearSig
}
