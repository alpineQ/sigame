package main

import (
	"slices"
	"testing"
)

// ladderTheme — тема с обычной возрастающей лесенкой.
func ladderTheme(name string, prices ...int) PackTheme {
	t := PackTheme{Name: name}
	for _, p := range prices {
		t.Questions = append(t.Questions, PackQuestion{Price: p, Text: name, Answer: "x"})
	}
	return t
}

// testPack повторяет форму «Игры 1»: первый раунд из пяти тем по 6 вопросов
// (одна из них — со связками цен, как Famous People Mugshots), затем два
// игровых раунда по 8 и финал.
func testPack() Pack {
	r1 := PackRound{Name: "Раунд 1"}
	for _, n := range []string{"A", "B", "C", "D"} {
		r1.Themes = append(r1.Themes, ladderTheme(n, 100, 200, 300, 400, 500, 600))
	}
	r1.Themes = append(r1.Themes, ladderTheme("Ties", 150, 150, 300, 450, 450, 600))

	// short > 0 делает одну тему раунда короче остальных — движок обязан добить
	// её бонусной клеткой, как «...такой молодой и юный...» в третьем раунде.
	mk := func(name string, count, short int) PackRound {
		rd := PackRound{Name: name}
		for i := 0; i < 5; i++ {
			n := count
			if i == 0 && short > 0 {
				n = short
			}
			var prices []int
			for j := 1; j <= n; j++ {
				prices = append(prices, j*200)
			}
			rd.Themes = append(rd.Themes, ladderTheme(name+string(rune('a'+i)), prices...))
		}
		return rd
	}
	return Pack{
		Name:   "test",
		Rounds: []PackRound{r1, mk("Раунд 2", 8, 0), mk("Раунд 3", 9, 8), {Name: "Финал", Final: true, Themes: []PackTheme{ladderTheme("F", 0)}}},
	}
}

func newTestGame(seed int64) *Game {
	g := &Game{srcPack: testPack(), byID: map[string]*Player{}, taken: map[string]bool{},
		approx: map[string]bool{}, immunity: map[string]bool{}, conns: map[*Conn]bool{}}
	g.layoutModifiers(seed)
	return g
}

func TestBonusCellsAddedToEveryFirstRoundTheme(t *testing.T) {
	for seed := int64(1); seed <= 50; seed++ {
		g := newTestGame(seed)
		seen := map[string]int{}
		for ti, th := range g.pack.Rounds[0].Themes {
			src := g.srcPack.Rounds[0].Themes[ti]
			if len(th.Questions) != len(src.Questions)+1 {
				t.Fatalf("seed %d, тема %q: вопросов %d, ожидалось %d",
					seed, th.Name, len(th.Questions), len(src.Questions)+1)
			}
			bonuses := 0
			for _, q := range th.Questions {
				if q.Modifier != "" {
					bonuses++
					seen[q.Modifier]++
				}
			}
			if bonuses != 1 {
				t.Fatalf("seed %d, тема %q: бонусов %d, ожидался 1", seed, th.Name, bonuses)
			}
		}
		if len(seen) != len(bonusCells) {
			t.Fatalf("seed %d: розданы бонусы %v, ожидались все %d", seed, seen, len(bonusCells))
		}
		for mod, n := range seen {
			if n != 1 {
				t.Fatalf("seed %d: бонус %q роздан %d раз", seed, mod, n)
			}
		}
	}
}

func TestBonusInsertionKeepsPricesSaneAndTiesIntact(t *testing.T) {
	for seed := int64(1); seed <= 50; seed++ {
		g := newTestGame(seed)
		for _, th := range g.pack.Rounds[0].Themes {
			for i := 1; i < len(th.Questions); i++ {
				if th.Questions[i].Price < th.Questions[i-1].Price {
					t.Fatalf("seed %d, тема %q: цены не возрастают: %v", seed, th.Name, prices(th))
				}
			}
			if th.Name != "Ties" {
				continue
			}
			// Связки исходника: вопросы 0-1 и 3-4 стоили одинаково.
			var content []PackQuestion
			for _, q := range th.Questions {
				if q.Modifier == "" {
					content = append(content, q)
				}
			}
			if content[0].Price != content[1].Price || content[3].Price != content[4].Price {
				t.Fatalf("seed %d: связки цен разъехались: %v", seed, prices(th))
			}
		}
	}
}

func TestFixedPricesSurviveBonusCells(t *testing.T) {
	p := testPack()
	p.FixedPrices = true
	p.Rounds[2].Themes[0] = ladderTheme("Short", 600, 800, 1000, 1200, 1600, 1800, 2000, 2200)
	g := &Game{srcPack: p}
	for seed := int64(1); seed <= 50; seed++ {
		g.layoutModifiers(seed)
		for ri, round := range g.pack.Rounds {
			for ti, theme := range round.Themes {
				want := prices(p.Rounds[ri].Themes[ti])
				var got []int
				for _, q := range theme.Questions {
					if q.Answer != "" {
						got = append(got, q.Price)
					} else if !slices.Contains(want, q.Price) {
						t.Fatalf("seed %d, %s: unexpected bonus price %d", seed, theme.Name, q.Price)
					}
				}
				if !slices.Equal(got, want) || !slices.IsSorted(prices(theme)) {
					t.Fatalf("seed %d, %s: board %v, original %v", seed, theme.Name, prices(theme), want)
				}
			}
		}
	}
}

func TestOverlayModifiersNeverEatQuestions(t *testing.T) {
	for seed := int64(1); seed <= 50; seed++ {
		g := newTestGame(seed)
		for ri := 1; ri <= 2; ri++ {
			rd := g.pack.Rounds[ri]
			withMod := 0
			for ti, th := range rd.Themes {
				srcN := len(g.srcPack.Rounds[ri].Themes[ti].Questions)
				perTheme := 0
				for qi, q := range th.Questions {
					if q.Modifier == "" {
						continue
					}
					perTheme++
					withMod++
					if len(th.Questions) == srcN && q.Text == "" {
						t.Fatalf("seed %d: накладываемый %q сел на пустую клетку", seed, q.Modifier)
					}
					lo, hi := modifierWindow(q.Modifier, len(th.Questions))
					if len(th.Questions) == srcN && (qi < lo || qi > hi) {
						t.Fatalf("seed %d: %q на позиции %d, окно [%d;%d]", seed, q.Modifier, qi, lo, hi)
					}
				}
				if perTheme > 1 {
					t.Fatalf("seed %d, тема %q: модификаторов %d, максимум 1", seed, th.Name, perTheme)
				}
			}
			if withMod != 5 {
				t.Fatalf("seed %d, раунд %d: модификаторов %d, ожидалось 5", seed, ri, withMod)
			}
		}
	}
}

// Тема короче раунда должна выравниваться бонусной клеткой, а не оставаться
// куцей: столбцы на табло обязаны быть одной длины.
func TestShortThemeIsLevelledUpWithBonusCell(t *testing.T) {
	for seed := int64(1); seed <= 50; seed++ {
		g := newTestGame(seed)
		rd := g.pack.Rounds[2]
		maxN := 0
		for _, th := range rd.Themes {
			if len(th.Questions) > maxN {
				maxN = len(th.Questions)
			}
		}
		for _, th := range rd.Themes {
			if len(th.Questions) != maxN {
				t.Fatalf("seed %d: тема %q — %d клеток, у остальных %d", seed, th.Name, len(th.Questions), maxN)
			}
		}
		short := rd.Themes[0]
		bonuses := 0
		for _, q := range short.Questions {
			if q.Text == "" || q.Modifier != "" && q.Answer == "" {
				bonuses++
			}
		}
		if bonuses != 1 {
			t.Fatalf("seed %d: в добитой теме %d бонусных клеток, ожидалась 1", seed, bonuses)
		}
	}
}

func TestApproxOnlyInSecondRoundAndFinalUntouched(t *testing.T) {
	for seed := int64(1); seed <= 50; seed++ {
		g := newTestGame(seed)
		for ri, rd := range g.pack.Rounds {
			for _, th := range rd.Themes {
				for _, q := range th.Questions {
					if q.Modifier == "approxAnswers" && ri != 1 {
						t.Fatalf("seed %d: приблизительные ответы в раунде %d", seed, ri)
					}
					if rd.Final && q.Modifier != "" {
						t.Fatalf("seed %d: модификатор %q в финале", seed, q.Modifier)
					}
				}
			}
		}
	}
}

func TestRelayoutDoesNotAccumulateBonusCells(t *testing.T) {
	g := newTestGame(7)
	before := len(g.pack.Rounds[0].Themes[0].Questions)
	for i := 0; i < 5; i++ {
		g.layoutModifiers(int64(100 + i))
		if got := len(g.pack.Rounds[0].Themes[0].Questions); got != before {
			t.Fatalf("после %d-й пересборки вопросов %d, было %d", i+1, got, before)
		}
	}
}

func prices(t PackTheme) []int {
	var out []int
	for _, q := range t.Questions {
		out = append(out, q.Price)
	}
	return out
}
