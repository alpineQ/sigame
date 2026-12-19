package main

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"svoyaigra/siqpack"
)

func interactiveFixture(t *testing.T) Pack {
	t.Helper()
	filename := filepath.Join(t.TempDir(), "test.siq")
	file, err := os.Create(filename)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(file)
	for name, content := range map[string]string{
		"Images/q.png": "q", "Images/a.png": "a",
		"content.xml": `<package version="5"><rounds><round><themes><theme name="Test"><questions>
  <question price="100" type="forAll"><params>
  <param name="question"><item>Yes?</item></param>
  <param name="answerType">select</param>
  <param name="answerOptions" type="group"><param name="A"><item>Да</item></param><param name="B"><item>Нет</item></param></param>
  </params><right><answer>B</answer></right></question>
  <question price="200"><info><showmanComments>Secret</showmanComments></info><params>
  <param name="question"><item type="image" isRef="True">q.png</item></param>
  <param name="answer"><item type="image" isRef="True">q.png</item><item type="image" isRef="True">a.png</item></param>
  <param name="answerType">point</param><param name="answerDuration">90</param><param name="answerDeviation">0.1</param>
  </params><right><answer>0.5,0.5,2</answer></right></question>
  </questions></theme></themes></round></rounds></package>`,
	} {
		w, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = fmt.Fprint(w, content); e != nil {
			t.Fatal(e)
		}
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	if err = file.Close(); err != nil {
		t.Fatal(err)
	}
	pkg, err := siqpack.Open(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer pkg.Close()
	pack, media := adaptSiq(pkg)
	if len(media) != 2 {
		t.Fatal(len(media))
	}
	return pack
}

func playQuestion(t *testing.T, q PackQuestion) (*Game, string, string) {
	t.Helper()
	g := NewGame(Pack{}, 30000, 15000, "host")
	g.started = true
	g.pack = Pack{Rounds: []PackRound{{Themes: []PackTheme{{Questions: []PackQuestion{q}}}}}}
	a := g.addOrReconnect("A", "").ID
	b := g.addOrReconnect("B", "").ID
	g.pick(0, 0, 0)
	t.Cleanup(func() { g.mu.Lock(); defer g.mu.Unlock(); g.clearTimer() })
	return g, a, b
}

func TestInteractiveChoice(t *testing.T) {
	pack := interactiveFixture(t)
	g0 := NewGame(pack, 30000, 15000, "host")
	qs := g0.pack.Rounds[0].Themes[0].Questions
	var q PackQuestion
	for _, candidate := range qs {
		if len(candidate.Options) > 0 {
			q = candidate
		}
	}
	g, a, b := playQuestion(t, q)
	c := g.current
	id := c.SubmissionID
	if id == "" || c.Phase != "allAnswering" || c.BuzzOpen || g.buzz(a) || c.TimerRemainingMs != 15000 || q.Answer != "Нет" {
		t.Fatal(c, q)
	}
	if g.roundAnswer(a, "B") || g.submitInteractive(a, id, "C", nil, nil) || g.submitInteractive(a, "stale", "A", nil, nil) {
		t.Fatal("invalid answer accepted")
	}
	if !g.submitInteractive(a, id, "B", nil, nil) || g.submitInteractive(a, id, "A", nil, nil) {
		t.Fatal("expected only first valid answer")
	}
	if g.buildCurrent(false, b).Answerers[0].Answer != nil || g.buildCurrent(false, "").Answer != "" || *g.buildCurrent(false, a).Answerers[0].Answer != "Нет" {
		t.Fatal("visibility")
	}
	if !g.submitInteractive(b, id, "A", nil, nil) {
		t.Fatal("second player")
	}
	g.startAllJudging()
	g.reveal()
	if c.Phase != "answer" || g.byID[a].Score != q.Price || g.byID[b].Score != -q.Price || c.TimerEndsAt != 0 || !g.taken["0-0-0"] {
		t.Fatal(c)
	}
}

func TestPointRevealAndTimeout(t *testing.T) {
	q := interactiveFixture(t).Rounds[0].Themes[0].Questions[1]
	q.Modifier = "allPlay"
	g, a, b := playQuestion(t, q)
	c := g.current
	id := c.SubmissionID
	if id == "" || c.TimerRemainingMs != 90000 || !q.Target.contains(Point{.55, .5}) || q.Target.contains(Point{.56, .5}) || !q.Target.contains(Point{.5, .6}) {
		t.Fatal(q)
	}
	x, y, bad := .55, .5, 1.1
	if g.submitInteractive(a, id, "", &x, nil) || g.submitInteractive(a, id, "", &bad, &y) || !g.submitInteractive(a, id, "", &x, &y) {
		t.Fatal("invalid point handling")
	}
	screen, host := g.buildCurrent(false, ""), g.buildCurrent(true, "")
	if screen.Target != nil || screen.Answerers[0].Point != nil || screen.AnswerImages != nil || screen.Comments != "" || host.Target == nil || host.Comments != "Secret" {
		t.Fatal("visibility")
	}
	g.onTimeUp()
	screen = g.buildCurrent(false, "")
	if screen.Target == nil || screen.Answerers[0].Point == nil || len(screen.AnswerImages) != 2 || screen.AnswerImage != screen.AnswerImages[0] || screen.Comments != "" || strings.Contains(screen.Answer, "0.5") {
		t.Fatal(screen)
	}
	if g.byID[a].Score != 200 || g.byID[b].Score != 0 || g.submitInteractive(b, id, "", &x, &y) {
		t.Fatal("timeout scoring")
	}
}

func TestTimerAndDoubleAward(t *testing.T) {
	g, a, b := playQuestion(t, PackQuestion{Price: 200, DurationMs: 90000})
	if g.current.TimerRemainingMs != 90000 || !g.buzz(a) || g.current.TimerRemainingMs != 90000 {
		t.Fatal("pack timer")
	}
	g.reject()
	if !g.buzz(b) {
		t.Fatal("second buzz")
	}
	g.accept(true)
	g.accept(true)
	g.reject()
	if g.byID[b].Score != 400 || g.byID[a].Score != -200 {
		t.Fatal("award must be final")
	}
	g, a, _ = playQuestion(t, PackQuestion{Price: 300, Modifier: "allPlay"})
	g.openAllPlay()
	if !g.roundAnswer(a, "test") {
		t.Fatal("text answer")
	}
	g.startAllJudging()
	g.judgeAllPlay(a, true, true)
	if g.byID[a].Score != 600 {
		t.Fatal("double")
	}
	g.judgeAllPlay(a, false, false)
	if g.byID[a].Score != -300 {
		t.Fatal("rejudge")
	}
	g.judgeAllPlay(a, true, false)
	if g.byID[a].Score != 300 {
		t.Fatal("normal award")
	}
}

func TestInteractiveLayoutAndShield(t *testing.T) {
	pack := interactiveFixture(t)
	pack.Rounds = append([]PackRound{{}}, pack.Rounds...)
	g := NewGame(pack, 30000, 15000, "host")
	for seed := int64(1); seed <= 30; seed++ {
		g.layoutModifiers(seed)
		for _, q := range g.pack.Rounds[1].Themes[0].Questions {
			if q.Modifier != "allPlay" {
				t.Fatal("random modifier replaced an interactive question")
			}
		}
	}
	g, a, b := playQuestion(t, g.pack.Rounds[1].Themes[0].Questions[0])
	g.immunity[a] = true
	if !g.submitInteractive(a, g.current.SubmissionID, "A", nil, nil) {
		t.Fatal("expected a valid submission")
	}
	g.startAllJudging()
	if g.current.Results[a] != "shield" || g.immunity[a] || g.byID[a].Score != 0 || g.byID[b].Score != 0 {
		t.Fatal("shield or skipped answer scored incorrectly")
	}
}

func TestNormalQuestionDefaults(t *testing.T) {
	g, a, _ := playQuestion(t, PackQuestion{Price: 100})
	if !g.current.BuzzOpen || g.current.TimerRemainingMs != 30000 || !g.buzz(a) || g.current.TimerRemainingMs != 15000 {
		t.Fatal("ordinary question must keep both default windows")
	}
	g.accept(false)
	if g.byID[a].Score != 100 {
		t.Fatal("ordinary award")
	}
}
