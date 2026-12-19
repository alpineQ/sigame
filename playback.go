package main

type SoundSettings struct {
	Volume int    `json:"volume"`
	Muted  bool   `json:"muted"`
	Music  string `json:"music"`
}

func (s SoundSettings) valid() bool {
	return s.Volume >= 0 && s.Volume <= 100 && (s.Music == "auto" || s.Music == "winter" || s.Music == "classic" || s.Music == "off")
}

// Each run has its own ID so delayed events from an old screen cannot
// advance the next clip or start the next question's timer.
type Playback struct {
	ID     string `json:"id"`
	File   string `json:"file"`
	Video  bool   `json:"video"`
	Status string `json:"status"`
	Mode   string `json:"mode"`
	Index  int    `json:"index"`
	Count  int    `json:"count"`
	files  []string
}

func newPlayback(q *PackQuestion, answer bool) *Playback {
	if q == nil {
		return nil
	}
	video, audio, files := q.Video, q.Audio, q.Videos
	if answer {
		video, audio, files = q.AnswerVideo, q.AnswerAudio, nil
	}
	if len(files) == 0 {
		switch {
		case video != "":
			files = []string{video}
		case audio != "":
			files = []string{audio}
		default:
			return nil
		}
	}
	p := &Playback{Video: video != "" || (!answer && len(q.Videos) > 0), Mode: "auto", files: files, Count: len(files)}
	p.start(0)
	return p
}

func (p *Playback) start(index int) {
	p.ID = genID()
	p.Index, p.File, p.Status = index, p.files[index], "loading"
}

func (p *Playback) holdsTimer() bool {
	return p != nil && p.Status != "ended" && p.Status != "buzzed"
}

func (g *Game) playback() *Playback {
	if g.final != nil {
		return g.final.Media
	}
	if g.current != nil {
		return g.current.Media
	}
	return nil
}

func (g *Game) showAnswer(c *Current) {
	c.Phase = "answer"
	c.Media = newPlayback(g.getQuestion(c.R, c.Th, c.Q), true)
}

func (g *Game) finishPlayback(p *Playback) {
	p.Status = "ended"
	if c := g.current; c != nil && c.Media == p && c.WaitingForMedia {
		g.runTimer(c.TimerRemainingMs)
	}
}

func (g *Game) screenEvent(id, event string) bool {
	p := g.playback()
	if p == nil || p.ID != id || (p.Status != "loading" && p.Status != "playing") {
		return false
	}
	switch event {
	case "playing", "error":
		if p.Status == event {
			return false
		}
		p.Status = event
	case "ended":
		if p.Index+1 < p.Count {
			p.start(p.Index + 1)
		} else {
			g.finishPlayback(p)
		}
	default:
		return false
	}
	return true
}

func (g *Game) controlMedia(a inAction) {
	p := g.playback()
	if p == nil || p.ID != a.MediaID {
		return
	}
	switch a.Command {
	case "skip":
		g.finishPlayback(p)
		return
	case "pause":
		if p.Status == "playing" || p.Status == "loading" {
			p.Status = "paused"
		}
		return
	case "resume":
		if p.Status != "paused" && p.Status != "buzzed" {
			return
		}
		p.Status = "loading"
	case "replay":
		p.start(0)
	case "clip":
		if a.Index < 0 || a.Index >= p.Count {
			return
		}
		p.start(a.Index)
	case "auto", "tv", "mp4", "webm":
		if !p.Video {
			return
		}
		p.Mode = a.Command
		p.start(p.Index)
	default:
		return
	}
	// A replay suspends only the unused part of the current time budget.
	if c := g.current; c != nil && c.Media == p && c.TimerEndsAt != 0 {
		remaining := max(0, c.TimerEndsAt-nowMs())
		if c.Phase == "buzzer" {
			c.BuzzRemainingMs = remaining
		}
		g.clearTimer()
		g.runTimer(remaining)
	}
}
