package main

import (
	"math"
	"strconv"
	"strings"

	"svoyaigra/siqpack"
)

// Coordinates are fractions of the original image, independent of display zoom.
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type Target struct {
	Point
	Aspect float64 `json:"aspect"`
	Radius float64 `json:"radius"`
}

func (p Point) valid() bool {
	return p.X >= 0 && p.X <= 1 && p.Y >= 0 && p.Y <= 1
}

func parseTarget(answer string, radius float64) *Target {
	parts := strings.Split(answer, ",")
	if len(parts) < 2 || len(parts) > 3 || !(radius > 0) || math.IsInf(radius, 0) {
		return nil
	}
	t := Target{Aspect: 1, Radius: radius}
	fields := []*float64{&t.X, &t.Y, &t.Aspect}
	for i, s := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return nil
		}
		*fields[i] = v
	}
	if !t.valid() || t.Aspect <= 0 {
		return nil
	}
	return &t
}

func (t Target) contains(p Point) bool {
	// SIQ measures both axes in units of image height.
	return math.Hypot((p.X-t.X)*t.Aspect, p.Y-t.Y) <= t.Radius+1e-12
}

func (q PackQuestion) interactive() bool { return q.Target != nil || len(q.Options) > 0 }

func (q *PackQuestion) configureAnswer(src siqpack.Question) string {
	raw := strings.Join(src.Right, " / ")
	if len(src.Right) == 0 {
		return raw
	}
	switch src.AnswerType {
	case "point":
		if q.Image != "" {
			q.Target = parseTarget(src.Right[0], src.Deviation)
			if q.Target != nil {
				return "Правильная область отмечена на картинке"
			}
		}
	case "select":
		labels := map[string]string{}
		for _, opt := range src.Options {
			labels[opt.Key] = opt.Text
		}
		if len(labels) < 2 || len(labels) != len(src.Options) {
			return raw
		}
		var right []string
		keys := map[string]bool{}
		for _, key := range src.Right {
			if labels[key] == "" {
				return raw
			}
			keys[key] = true
			right = append(right, labels[key])
		}
		q.Options = src.Options
		q.CorrectOptions = keys
		return strings.Join(right, " / ")
	}
	return raw
}

func (g *Game) duration(fallback int64) int64 {
	c := g.current
	if ms := g.getQuestion(c.R, c.Th, c.Q).DurationMs; ms > 0 {
		return ms
	}
	return fallback
}

func multiplier(double bool) int {
	if double {
		return 2
	}
	return 1
}

// A submission belongs to one opening of one question. Reconnects and
// delayed messages cannot replace an answer or apply it to a new question.
func (g *Game) submitInteractive(id, submissionID, choice string, x, y *float64) bool {
	c := g.current
	if c == nil || c.Phase != "allAnswering" || submissionID == "" || c.SubmissionID != submissionID || g.byID[id] == nil || (!c.WaitingForMedia && nowMs() >= c.TimerEndsAt) {
		return false
	}
	if _, submitted := c.Answers[id]; submitted {
		return false
	}
	q := g.getQuestion(c.R, c.Th, c.Q)
	if q.Target != nil {
		if x == nil || y == nil || choice != "" {
			return false
		}
		p := Point{*x, *y}
		if !p.valid() {
			return false
		}
		c.Points[id] = p
	} else {
		if x != nil || y != nil || q.optionLabel(choice) == "" {
			return false
		}
	}
	c.Answers[id] = choice
	for _, p := range g.players {
		if _, ok := c.Answers[p.ID]; p.Connected && !ok {
			return true
		}
	}
	g.startAllJudging()
	return true
}

func (q PackQuestion) optionLabel(key string) string {
	for _, o := range q.Options {
		if o.Key == key {
			return o.Text
		}
	}
	return ""
}

func (g *Game) scoreInteractive() {
	c := g.current
	q := g.getQuestion(c.R, c.Th, c.Q)
	for _, p := range g.players {
		choice, ok := c.Answers[p.ID]
		if !ok {
			continue
		}
		correct := q.CorrectOptions[choice]
		if q.Target != nil {
			correct = q.Target.contains(c.Points[p.ID])
		}
		if !correct && g.immunity[p.ID] {
			delete(g.immunity, p.ID)
			c.Results[p.ID] = "shield"
			continue
		}
		g.judgeAllPlay(p.ID, correct, false)
	}
}
