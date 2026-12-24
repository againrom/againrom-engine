package ui

import (
	"image"
	"image/color"
	"slices"

	"againrom/pkg/render/text"
)

// SessionScoreRow names the words of the score panel, in patch.txt order.
type SessionScoreRow uint8

const (
	ScoreRowTitle SessionScoreRow = iota
	ScoreRowNotReady
	ScoreRowPlayerReady
	ScoreRowPlayerNotReady
	ScoreRowRed
	ScoreRowBlue
	ScoreRowLimit
	ScoreRowCount
)

// ScoreCard is the score panel of a session with a score rule, which stands in
// the QUESTS card's place and takes its key: a title over the sides' sums and
// the players. One without a title is none. List is what the arena's list
// shows, without a title elsewhere (R2-ENGINE-6144).
type ScoreCard struct {
	Title       string
	Teams, Rows []ScoreRow
	List        RoundResult
}

// ScoreRow is one line of the panel: its text at the left, its value at the
// right.
type ScoreRow struct {
	Text, Value string
	Ink         MessageInk
}

// texts are the panel's title and its lines.
func (c ScoreCard) texts() []string {
	out := []string{c.Title}
	for _, r := range slices.Concat(c.Teams, c.Rows) {
		out = append(out, r.Text+" "+r.Value)
	}
	return out
}

// SetScoreCard sets the score panel.
func (v *Viewer) SetScoreCard(c ScoreCard) {
	if v.score.Title == c.Title && slices.Equal(v.score.Teams, c.Teams) && slices.Equal(v.score.Rows, c.Rows) &&
		v.score.List.Title == c.List.Title && slices.Equal(v.score.List.Rows, c.List.Rows) {
		return
	}
	v.score = c
	v.questSerial++
}

// scorePanel is the panel in frame pixels with its shadow, one step high.
var scorePanel = image.Rect(10, 20, 274, 20+72)

const (
	scoreInset     = 32
	scoreTitleRise = 20 // the title's row
	scoreTeamsRise = 32 // the two sums' rows with their gap
	scoreRowPitch  = 11
)

func (c ScoreCard) card(f *text.Font, art *TipPanelArt, shade func(MessageInk) (color.RGBA, bool)) *image.RGBA {
	if f == nil || f.Height() <= 0 {
		return nil
	}
	pitch := max(scoreRowPitch, f.Height())
	w, h := scorePanel.Dx(), scorePanel.Dy()+(len(c.Teams)+len(c.Rows)+4)/3*32
	box := image.Rect(0, 0, w, h)
	out := image.NewRGBA(box)
	title := dialogLine{Runs: []inkRun{{Text: c.Title}}, At: image.Pt((w-f.Advance(c.Title))/2, scoreInset),
		Ink: messageInkColor(MessageWhite), Shadow: messageShadow}
	ComposeTipPanel(out, TipPanelView{Rect: box, Art: art, Font: f, list: &[]dialogLine{title}})
	draw := func(rows []ScoreRow, y int) {
		for _, r := range rows {
			right := w - scoreInset - f.Advance(r.Value)
			drawInked(out, f, menuFit(f).Fit(r.Text, right-scoreInset-f.Advance(" ")), scoreInset, y, r.Ink, shade)
			drawInked(out, f, r.Value, right, y, r.Ink, shade)
			y += pitch
		}
	}
	y := scoreInset + scoreTitleRise
	draw(c.Teams, y)
	if len(c.Teams) != 0 {
		y += scoreTeamsRise
	}
	draw(c.Rows, y)
	return out
}
