package ui

import (
	"image"
)

// replyPress is the reply row a primary press began on and the pointer
// position last seen, so a stationary pointer does not take the light back
// from the keys.
type replyPress struct {
	row     int
	pointer image.Point
}

// replyDigit is the reply number a digit key chose this tick, or 0.
func replyDigit(in appInput, rows int) int {
	if !in.GroupKey || in.Viewer.Ctrl || in.Viewer.Alt || in.Viewer.Shift {
		return 0
	}
	if in.GroupDigit >= 1 && in.GroupDigit <= rows {
		return in.GroupDigit
	}
	return 0
}

// replyPage is a shown dialogue page that offers replies: a mission's notice
// or a town talk. off are the greyed rows and at the row under a window
// point, both from 1; mark lights one row and shows one pressed, 0 none.
type replyPage interface {
	count() int
	off(row int) bool
	lit() int
	at(x, y int) int
	mark(lit, held int)
}

type noticeReplies struct{ *Viewer }

func (n noticeReplies) count() int       { return n.NoticeReplyCount() }
func (n noticeReplies) off(row int) bool { return n.NoticeReplyOff(row) }
func (n noticeReplies) lit() int         { return n.noticeReplyLit }
func (n noticeReplies) at(x, y int) int  { return n.noticeReplyAt(x, y) }
func (n noticeReplies) mark(lit, held int) {
	n.SetDialogueReplyLit(lit)
	n.SetDialogueReplyHeld(held)
}

// TownReplyScreen is a town whose talk may offer replies.
type TownReplyScreen interface {
	// TownReplies are the open page's reply rows, none for a page with its
	// button.
	TownReplies() TownReplies
	MarkTownReply(lit, held int)
	ChooseTownReply(k int) TownAction
}

// townReplyPage is the open town talk's page as a replyPage.
type townReplyPage struct {
	a    *App
	town TownReplyScreen
	page TownReplies
}

// townReplies is the open town talk's page; false when it offers no choice.
func (a *App) townReplies() (townReplyPage, bool) {
	town, ok := a.flow.town.(TownReplyScreen)
	if !ok {
		return townReplyPage{}, false
	}
	page := town.TownReplies()
	return townReplyPage{a: a, town: town, page: page}, len(page.Rows) > 0
}

func (t townReplyPage) count() int         { return len(t.page.Rows) }
func (t townReplyPage) lit() int           { return t.page.Lit }
func (t townReplyPage) mark(lit, held int) { t.town.MarkTownReply(lit, held) }
func (t townReplyPage) off(row int) bool {
	return row >= 1 && row <= len(t.page.Off) && t.page.Off[row-1]
}
func (t townReplyPage) at(x, y int) int {
	p, inside := t.a.windowToNativeFrame(x, y)
	pic, shown := townDialogue(t.a.flow.town)
	if !inside || !shown || pic == nil {
		return 0
	}
	p = p.Sub(townDialogueOrigin(pic))
	var rows controlLayout
	for i, r := range t.page.Rows {
		rows = append(rows, controlRow{id: i + 1, rect: r})
	}
	row, _ := rows.under(p)
	return row.id
}

// stepDialogueReplies drives page v, which shows replies, and answers
// the reply chosen this tick, or 0. Keys 1 to N choose; Tab and the arrows
// move the light and Enter chooses the lit reply; a primary press and release on the
// same row chooses it. Escape is not read here: the talk refuses it while a
// reply can end it. Every pointer edge is consumed, as the one button's are.
func (a *App) stepDialogueReplies(v replyPage, in *appInput) int {
	rows := v.count()
	lit := v.lit()
	at := image.Pt(in.CursorX, in.CursorY)
	row := v.at(in.CursorX, in.CursorY)
	if v.off(row) {
		row = 0
	}
	if at != a.reply.pointer {
		a.reply.pointer = at
		if row > 0 {
			lit = row
		}
	}
	window := windowSpec{Arrows: true}
	for i := range rows {
		window.Controls = append(window.Controls, controlSpec{ID: i + 1, Disabled: v.off(i + 1)})
	}
	by := window.step(*in, lit)
	chosen := 0
	switch {
	case in.Close || in.Unfocused:
		a.reply.row = 0
	case replyDigit(*in, rows) > 0:
		if d := replyDigit(*in, rows); !v.off(d) {
			chosen = d
			in.GroupKey = false
		}
	case by != 0:
		lit = window.walk(lit, by)
	case in.Enter && lit > 0:
		chosen = lit
	}
	if in.PrimaryPressed && row > 0 {
		a.reply.row, lit = row, row
	}
	if in.PrimaryReleased {
		if chosen == 0 && row > 0 && row == a.reply.row {
			chosen = row
		}
		a.reply.row = 0
	}
	in.PrimaryPressed, in.PrimaryReleased = false, false
	if chosen > 0 {
		a.reply.row = 0
		return chosen
	}
	held := 0
	if row > 0 && row == a.reply.row {
		held = row
	}
	v.mark(lit, held)
	return 0
}
