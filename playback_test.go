package main

import (
	"fmt"
	"testing"
)

func TestPlaybackWaitsForLastClip(t *testing.T) {
	g, a, _ := playQuestion(t, PackQuestion{Video: "1.mp4", Videos: []string{"1.mp4", "2.mp4"}, AnswerVideo: "answer.mp4"})
	c := g.current
	first := c.Media.ID
	if !c.BuzzOpen || c.TimerEndsAt != 0 || g.buildCurrent(false, a).Timer != nil {
		t.Fatal("players must be able to buzz while video loads without a countdown")
	}
	g.screenEvent(first, "playing")
	g.controlMedia(inAction{MediaID: first, Command: "pause"})
	if g.screenEvent(first, "ended") || c.TimerEndsAt != 0 {
		t.Fatal("paused media cannot advance")
	}
	g.controlMedia(inAction{MediaID: first, Command: "resume"})
	g.screenEvent(first, "ended")
	second := c.Media.ID
	if first == second || c.Media.File != "2.mp4" || g.screenEvent(first, "ended") || c.TimerEndsAt != 0 {
		t.Fatal("playlist advanced incorrectly")
	}
	g.screenEvent(second, "error")
	if c.TimerEndsAt != 0 || c.Media.Status != "error" {
		t.Fatal("error spent question time")
	}
	g.controlMedia(inAction{MediaID: second, Command: "tv"})
	if c.Media.Mode != "tv" || c.Media.Index != 1 || !g.screenEvent(c.Media.ID, "ended") || c.TimerEndsAt == 0 {
		t.Fatal("the last clip should start the timer")
	}
	c.TimerEndsAt = nowMs() + 7000
	g.controlMedia(inAction{MediaID: c.Media.ID, Command: "replay"})
	if c.TimerEndsAt != 0 || c.Media.Index != 0 || c.BuzzRemainingMs > 7000 {
		t.Fatal("replay did not preserve remaining time")
	}
	g.controlMedia(inAction{MediaID: c.Media.ID, Command: "skip"})
	if c.TimerEndsAt == 0 || c.TimerRemainingMs > 7000 {
		t.Fatal("skip reset the timer")
	}
	g.reveal()
	if c.Media.File != "answer.mp4" || c.TimerEndsAt != 0 {
		t.Fatal("incorrect playback on reveal")
	}
}

func TestBuzzDuringPlayback(t *testing.T) {
	g, a, b := playQuestion(t, PackQuestion{Audio: "song.mp3", AnswerAudio: "answer.mp3"})
	c := g.current
	if !g.buzz(a) || c.Media.Status != "buzzed" || c.TimerEndsAt == 0 || c.TimerRemainingMs != 15000 {
		t.Fatal("buzz should pause media and start the answer clock")
	}
	g.reject()
	if !c.BuzzOpen || c.Media.Status != "loading" || c.TimerEndsAt != 0 {
		t.Fatal("wrong answer should resume playback without counting down")
	}
	id := c.Media.ID
	g.buzz(b)
	g.accept(false)
	if c.Media.File != "answer.mp3" || g.screenEvent(id, "ended") {
		t.Fatal("a stale event affected the answer")
	}
}

func TestOnlyScreenCanEndPlayback(t *testing.T) {
	g, _, _ := playQuestion(t, PackQuestion{Video: "video.mp4", Modifier: "stake"})
	p := g.playback()
	event := []byte(fmt.Sprintf(`{"t":"mediaEvent","event":"ended","mediaId":%q}`, p.ID))
	g.handle(&Conn{role: "player"}, event)
	g.handle(&Conn{role: "screen"}, []byte(fmt.Sprintf(`{"t":"host","action":{"a":"media","command":"skip","mediaId":%q}}`, p.ID)))
	if p.Status != "loading" {
		t.Fatal("wrong role changed playback")
	}
	g.handle(&Conn{role: "screen"}, event)
	if p.Status != "ended" {
		t.Fatal("screen failed to end playback")
	}
}

func TestInteractivePlayback(t *testing.T) {
	q := PackQuestion{Video: "video.mp4", Modifier: "allPlay", Options: interactiveFixture(t).Rounds[0].Themes[0].Questions[0].Options}
	g, a, _ := playQuestion(t, q)
	c := g.current
	if c.TimerEndsAt != 0 || !g.submitInteractive(a, c.SubmissionID, q.Options[0].Key, nil, nil) {
		t.Fatal("choice while video is playing")
	}
	g.screenEvent(c.Media.ID, "ended")
	if c.TimerEndsAt == 0 || c.TimerRemainingMs != 15000 {
		t.Fatal("interactive timer did not start")
	}
}
