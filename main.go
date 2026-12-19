package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"math"
	mrand "math/rand"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"svoyaigra/siqpack"
)

//go:embed all:client/dist
var distFS embed.FS

// ---------- Формат пакета ----------

type PackQuestion struct {
	Images         []string
	Videos         []string
	Price          int    `json:"price"`
	Text           string `json:"text"`
	Image          string `json:"image"`
	Audio          string `json:"audio"`
	Video          string `json:"video"`
	Answer         string `json:"answer"`
	AnswerImage    string `json:"answerImage"`
	AnswerImages   []string
	Comments       string
	DurationMs     int64
	Options        []siqpack.Option
	CorrectOptions map[string]bool
	Target         *Target
	ForAll         bool
	AnswerAudio    string `json:"answerAudio"`
	AnswerVideo    string `json:"answerVideo"`
	Modifier       string `json:"modifier"`
}
type PackTheme struct {
	Name      string         `json:"name"`
	Questions []PackQuestion `json:"questions"`
}
type PackRound struct {
	Name   string      `json:"name"`
	Final  bool        `json:"final"`
	Themes []PackTheme `json:"themes"`
}
type Pack struct {
	Name        string      `json:"name"`
	Rounds      []PackRound `json:"rounds"`
	FixedPrices bool        `json:"-"`
}

// ---------- Внутреннее состояние ----------

type Player struct {
	ID        string
	Name      string
	Score     int
	Connected bool
}

type Current struct {
	Media            *Playback
	WaitingForMedia  bool
	R, Th, Q         int
	Phase            string
	BuzzOpen         bool
	BuzzedBy         string
	Locked           map[string]bool
	TimerEndsAt      int64 // 0 = не идёт
	TimerRemainingMs int64 // -1 = не запускался
	BuzzRemainingMs  int64 // остаток окна кнопки, сохраняется на время ответа
	Modifier         string
	Stake            int // ставка для аукциона (модификатор stake); 0 = обычная цена
	Answers          map[string]string
	Results          map[string]string
	Points           map[string]Point
	Multipliers      map[string]int
	SubmissionID     string
}

type Final struct {
	Media      *Playback
	Phase      string
	Eliminated map[int]bool
	Wagers     map[string]int
	Answers    map[string]string
	Results    map[string]string
}

type Conn struct {
	ws       *websocket.Conn
	role     string // "host" | "screen" | "player" | ""
	playerID string
}

type Game struct {
	started     bool
	intro       []ThemeSlide
	sound       SoundSettings
	winterMusic bool
	mu          sync.Mutex
	// srcPack — пак как он пришёл из .siq, неизменен. pack — раскладка текущей
	// партии: копия srcPack со вставленными бонусными клетками и модификаторами.
	// Пересборка всегда идёт от srcPack, иначе бонусные клетки накапливались бы.
	srcPack    Pack
	pack       Pack
	players    []*Player
	byID       map[string]*Player
	taken      map[string]bool
	roundIndex int
	current    *Current
	final      *Final
	approx     map[string]bool
	immunity   map[string]bool
	layoutSeed int64 // сид раскладки модификаторов текущей партии
	buzzMs     int64 // окно на нажатие кнопки
	answerMs   int64 // окно на ответ после нажатия
	timerGen   int
	conns      map[*Conn]bool
	hostConn   *Conn
	hostKey    string
}

func nowMs() int64 { return time.Now().UnixMilli() }

func qkey(r, th, q int) string {
	return strconv.Itoa(r) + "-" + strconv.Itoa(th) + "-" + strconv.Itoa(q)
}

func genID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func NewGame(pack Pack, buzzMs, answerMs int64, hostKey string) *Game {
	g := &Game{
		sound:    SoundSettings{Volume: 70, Music: "auto"},
		srcPack:  pack,
		byID:     map[string]*Player{},
		taken:    map[string]bool{},
		approx:   map[string]bool{},
		immunity: map[string]bool{},
		buzzMs:   buzzMs,
		answerMs: answerMs,
		conns:    map[*Conn]bool{},
		hostKey:  hostKey,
	}
	g.layoutModifiers(newSeed())
	if g.isFinalRound(0) {
		g.startFinal()
	}
	return g
}

// newSeed берёт сид из криптостойкого источника: раскладка должна отличаться
// от партии к партии, но внутри партии оставаться неизменной.
func newSeed() int64 {
	var b [8]byte
	rand.Read(b[:])
	s := int64(binary.LittleEndian.Uint64(b[:]) &^ (1 << 63))
	return s
}

// ---------- Игроки ----------

func (g *Game) addOrReconnect(name, id string) *Player {
	if id != "" {
		if p, ok := g.byID[id]; ok {
			if name != "" {
				p.Name = name
			}
			p.Connected = true
			return p
		}
	}
	if name == "" {
		name = "Игрок"
	}
	p := &Player{ID: genID(), Name: name, Score: 0, Connected: true}
	g.players = append(g.players, p)
	g.byID[p.ID] = p
	return p
}

func (g *Game) kick(id string) {
	if _, ok := g.byID[id]; !ok {
		return
	}
	delete(g.byID, id)
	out := g.players[:0]
	for _, p := range g.players {
		if p.ID != id {
			out = append(out, p)
		}
	}
	g.players = out
	if g.current != nil && g.current.BuzzedBy == id {
		g.current.BuzzedBy = ""
	}
}

// ---------- Таймер ----------

func (g *Game) clearTimer() {
	g.timerGen++
	if g.current != nil {
		g.current.TimerEndsAt = 0
		g.current.WaitingForMedia = false
	}
}

func (g *Game) runTimer(ms int64) {
	if g.current == nil {
		return
	}
	if ms < 0 {
		ms = 0
	}
	g.timerGen++
	gen := g.timerGen
	g.current.TimerRemainingMs = ms
	g.current.WaitingForMedia = g.current.Media.holdsTimer()
	if g.current.WaitingForMedia {
		g.current.TimerEndsAt = 0
		return
	}
	g.current.TimerEndsAt = nowMs() + ms
	time.AfterFunc(time.Duration(ms)*time.Millisecond, func() {
		g.mu.Lock()
		if g.timerGen == gen && g.current != nil {
			g.onTimeUp()
			g.broadcast()
		}
		g.mu.Unlock()
	})
}

func (g *Game) onTimeUp() {
	c := g.current
	if c == nil {
		return
	}
	g.timerGen++
	c.TimerRemainingMs = 0
	c.TimerEndsAt = 0
	c.BuzzOpen = false
	if c.Modifier == "allPlay" && c.Phase == "allAnswering" {
		g.startAllJudging()
		return
	}
	if c.Phase == "answering" && c.BuzzedBy != "" {
		// Время на ответ истекло — засчитываем как неверный ответ:
		// −цена и кнопка открывается снова (или закрытие для «Кота в мешке»).
		g.reject()
		return
	}
	// Окно кнопки истекло, никто не ответил — раскрываем ответ.
	c.BuzzedBy = ""
	g.showAnswer(c)
	g.taken[qkey(c.R, c.Th, c.Q)] = true
}

// ---------- Обычный вопрос ----------

func (g *Game) getQuestion(r, th, q int) *PackQuestion {
	if r < 0 || r >= len(g.pack.Rounds) {
		return nil
	}
	rd := g.pack.Rounds[r]
	if th < 0 || th >= len(rd.Themes) {
		return nil
	}
	tm := rd.Themes[th]
	if q < 0 || q >= len(tm.Questions) {
		return nil
	}
	return &tm.Questions[q]
}

func (g *Game) pick(r, th, q int) {
	if g.final != nil {
		return
	}
	question := g.getQuestion(r, th, q)
	if question == nil || g.taken[qkey(r, th, q)] {
		return
	}
	g.clearTimer()
	g.current = &Current{
		Media: newPlayback(question, false),
		R:     r, Th: th, Q: q, Phase: "shown", BuzzOpen: false, BuzzedBy: "",
		Locked: map[string]bool{}, TimerEndsAt: 0, TimerRemainingMs: -1, BuzzRemainingMs: -1,
		Modifier: question.Modifier, Answers: map[string]string{}, Results: map[string]string{},
	}
	// Накладываемые модификаторы играются обычной кнопкой; они лишь меняют
	// расчёт очков или дают бонус за верный ответ.
	switch g.current.Modifier {
	case "allPlay":
		if question.interactive() {
			g.current.SubmissionID = genID()
			g.current.Points = make(map[string]Point)
			g.openAllPlay()
		}
	case "", "noRisk", "approxAnswers":
		g.openBuzzer()
	}
}

// answerValue — цена, которая начисляется/списывается за ответ: ставка для
// аукциона, иначе номинал вопроса.
func (g *Game) answerValue(c *Current) int {
	if c.Modifier == "stake" && c.Stake > 0 {
		return c.Stake
	}
	if q := g.getQuestion(c.R, c.Th, c.Q); q != nil {
		return q.Price
	}
	return 0
}

func (g *Game) openBuzzer() {
	if g.current == nil || g.current.Phase != "shown" || g.current.Modifier == "allPlay" {
		return
	}
	g.current.BuzzOpen = true
	g.current.BuzzedBy = ""
	g.current.Phase = "buzzer"
	g.current.BuzzRemainingMs = g.duration(g.buzzMs)
	g.runTimer(g.current.BuzzRemainingMs)
}

func (g *Game) resetBuzzer() {
	if g.current == nil || g.current.Modifier == "allPlay" || g.current.Phase == "answer" {
		return
	}
	g.clearTimer()
	g.current.BuzzOpen = false
	g.current.BuzzedBy = ""
	g.current.Locked = map[string]bool{}
	g.current.TimerRemainingMs = -1
	g.current.Phase = "shown"
	if p := g.current.Media; p != nil && p.Status == "buzzed" {
		p.Status = "loading"
	}
}

func (g *Game) buzz(playerID string) bool {
	c := g.current
	if c == nil || !c.BuzzOpen || c.BuzzedBy != "" {
		return false
	}
	if c.Locked[playerID] {
		return false
	}
	if _, ok := g.byID[playerID]; !ok {
		return false
	}
	c.BuzzedBy = playerID
	if p := c.Media; p.holdsTimer() {
		p.Status = "buzzed"
	}
	c.BuzzOpen = false
	c.Phase = "answering"
	// Сохраняем остаток окна кнопки и запускаем отдельный отсчёт на ответ.
	if c.TimerEndsAt != 0 {
		if r := c.TimerEndsAt - nowMs(); r >= 0 {
			c.BuzzRemainingMs = r
		} else {
			c.BuzzRemainingMs = 0
		}
	}
	g.runTimer(g.duration(g.answerMs))
	return true
}

func (g *Game) accept(double bool) {
	c := g.current
	if c == nil || c.Phase != "answering" || c.BuzzedBy == "" {
		return
	}
	g.clearTimer()
	if p := g.byID[c.BuzzedBy]; p != nil {
		p.Score += g.answerValue(c) * multiplier(double)
		// «Приблизительные ответы» — награда за верный ответ, а не за клетку:
		// право держится до конца раунда.
		if c.Modifier == "approxAnswers" {
			g.approx[p.ID] = true
		}
	}
	g.taken[qkey(c.R, c.Th, c.Q)] = true
	g.showAnswer(c)
	c.BuzzOpen = false
}

func (g *Game) reject() {
	c := g.current
	if c == nil || c.Phase != "answering" || c.BuzzedBy == "" {
		return
	}
	penalty := g.answerValue(c)
	if c.Modifier == "noRisk" {
		penalty = 0 // «Без риска» — неверный ответ ничего не стоит
	}
	if penalty > 0 && g.immunity[c.BuzzedBy] {
		penalty = 0 // щит гасит один штраф и расходуется
		delete(g.immunity, c.BuzzedBy)
	}
	if p := g.byID[c.BuzzedBy]; p != nil {
		p.Score -= penalty
	}
	c.Locked[c.BuzzedBy] = true
	c.BuzzedBy = ""

	// «Кот в мешке» и аукцион — отвечает только один игрок, кнопку не открываем.
	if c.Modifier == "catInBag" || c.Modifier == "stake" {
		g.clearTimer()
		c.BuzzOpen = false
		g.showAnswer(c)
		g.taken[qkey(c.R, c.Th, c.Q)] = true
		return
	}

	c.BuzzOpen = true
	c.Phase = "buzzer"
	if p := c.Media; p != nil && p.Status == "buzzed" {
		p.Status = "loading"
	}
	remaining := c.BuzzRemainingMs
	if remaining < 0 {
		remaining = g.buzzMs
	}
	c.BuzzRemainingMs = remaining
	if remaining <= 0 {
		g.onTimeUp()
	} else {
		g.runTimer(remaining)
	}
}

func (g *Game) reveal() {
	c := g.current
	if c == nil {
		return
	}
	g.clearTimer()
	if c.Phase == "allAnswering" && c.SubmissionID != "" {
		c.Phase = "allJudging"
		g.scoreInteractive()
	}
	g.taken[qkey(c.R, c.Th, c.Q)] = true
	g.showAnswer(c)
	c.BuzzOpen = false
}

func (g *Game) closeQuestion() {
	g.clearTimer()
	if g.current != nil {
		g.taken[qkey(g.current.R, g.current.Th, g.current.Q)] = true
	}
	g.current = nil
}

func (g *Game) adjustScore(id string, delta int) {
	if p := g.byID[id]; p != nil {
		p.Score += delta
	}
}
func (g *Game) setScore(id string, value int) {
	if p := g.byID[id]; p != nil {
		p.Score = value
	}
}

func (g *Game) gotoRound(index int) {
	if index < 0 || index >= len(g.pack.Rounds) {
		return
	}
	g.clearTimer()
	g.roundIndex = index
	g.current = nil
	g.approx = map[string]bool{}
	g.immunity = map[string]bool{}
	if g.isFinalRound(index) {
		g.startFinal()
	} else {
		g.final = nil
	}
}

// shutdown гасит сервер по команде ведущего. Пауза нужна, чтобы уходящее
// сообщение успело дойти до клиентов до закрытия сокетов: иначе они увидят
// обрыв связи и начнут переподключаться к тому, чего уже нет.
func (g *Game) shutdown() {
	log.Println("Ведущий выключил сервер")
	go func() {
		time.Sleep(400 * time.Millisecond)
		os.Exit(0)
	}()
}

type ThemeSlide struct {
	Round  string   `json:"round"`
	Themes []string `json:"themes"`
	Number int      `json:"number"`
	Total  int      `json:"total"`
}

func (g *Game) startGame() {
	if g.started {
		return
	}
	g.started = true
	for _, round := range g.pack.Rounds {
		for group := range slices.Chunk(round.Themes, 6) {
			slide := ThemeSlide{Round: round.Name, Number: len(g.intro) + 1}
			for _, theme := range group {
				slide.Themes = append(slide.Themes, theme.Name)
			}
			g.intro = append(g.intro, slide)
		}
	}
	for i := range g.intro {
		g.intro[i].Total = len(g.intro)
	}
	g.scheduleNextSlide()
}

func (g *Game) scheduleNextSlide() {
	if len(g.intro) == 0 {
		return
	}
	slide := &g.intro[0]
	time.AfterFunc(4*time.Second, func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		// Пропуск или новая партия отменяют таймер предыдущего слайда.
		if len(g.intro) == 0 || &g.intro[0] != slide {
			return
		}
		g.intro = g.intro[1:]
		g.scheduleNextSlide()
		g.broadcast()
	})
}

func (g *Game) resetGame() {
	g.clearTimer()
	g.started = false
	g.intro = nil
	g.layoutModifiers(newSeed()) // новая партия — новая раскладка бонусов
	g.taken = map[string]bool{}
	g.approx = map[string]bool{}
	g.immunity = map[string]bool{}
	g.current = nil
	g.roundIndex = 0
	for _, p := range g.players {
		p.Score = 0
	}
	if g.isFinalRound(0) {
		g.startFinal()
	} else {
		g.final = nil
	}
}

// ---------- Раскладка модификаторов ----------

// bonusCell описывает клеточный бонус: отдельная клетка без вопроса. Такие
// раздаются только в первом раунде, по одному на тему.
type bonusCell struct {
	mod   string
	title string
	hint  string
}

var bonusCells = []bonusCell{
	{"plusMinus", "➕➖ Плюс на минус", "Счёт выбранного игрока меняет знак."},
	{"askPoints", "🎁 Попроси очки", "Уговорите ведущего — он начислит столько, сколько сочтёт нужным."},
	{"gift", "🎒 Подарок", "Номинал клетки уходит выбранному игроку."},
	{"swapScore", "🔄 Обмен счётом", "Два игрока меняются счётом местами."},
	{"immunity", "🛡 Иммунитет", "Следующий неверный ответ игрока не штрафуется."},
}

// overlayPlan — накладываемые модификаторы по неигровым раундам, начиная со
// второго: по одному на тему, вопрос при этом задаётся как обычно.
var overlayPlan = [][]string{
	{"stake", "catInBag", "noRisk", "allPlay", "approxAnswers"},
	{"stake", "stake", "catInBag", "catInBag", "noRisk"},
}

// modifierWindow ограничивает, в какой части лесенки может стоять модификатор:
// торговаться за самую дешёвую клетку неинтересно, а «кот» на ней бессмыслен.
func modifierWindow(mod string, n int) (lo, hi int) {
	switch mod {
	case "stake", "noRisk":
		return (n * 2) / 3, n - 1 // верхняя треть
	case "catInBag":
		return n / 3, n - 1 // средняя и верхняя
	}
	return 0, n - 1
}

// roundLadder строит лесенку раунда, удлинённую на одну ступень: именно по ней
// расходятся цены темы после того, как в неё вклинивается бонусная клетка.
func roundLadder(rd PackRound) []int {
	first, step, maxN := 0, 0, 0
	for _, t := range rd.Themes {
		if len(t.Questions) > maxN {
			maxN = len(t.Questions)
		}
		for i, q := range t.Questions {
			if first == 0 || (q.Price > 0 && q.Price < first) {
				first = q.Price
			}
			if i > 0 {
				if d := q.Price - t.Questions[i-1].Price; d > 0 && (step == 0 || d < step) {
					step = d
				}
			}
		}
	}
	if maxN == 0 {
		return nil
	}
	if step == 0 {
		step = first // плоская тема: ступень равна её цене
	}
	ladder := make([]int, maxN+1)
	for i := range ladder {
		ladder[i] = first + i*step
	}
	return ladder
}

// При фиксированных ценах бонус получает номинал случайного вопроса.
// Случайная сторона вставки не даёт отличить бонус от вопроса по цене.
func insertBonusCell(t *PackTheme, b bonusCell, rnd *mrand.Rand, ladder []int, fixedPrices bool) {
	bonus := PackQuestion{Text: b.title + "\n\n" + b.hint, Modifier: b.mod}
	if fixedPrices && len(t.Questions) > 0 {
		i := rnd.Intn(len(t.Questions))
		bonus.Price = t.Questions[i].Price
		t.Questions = slices.Insert(t.Questions, i+rnd.Intn(2), bonus)
		return
	}

	// Группируем подряд идущие вопросы с равной ценой — связки.
	var groups [][]PackQuestion
	for _, q := range t.Questions {
		if n := len(groups); n > 0 && groups[n-1][0].Price == q.Price {
			groups[n-1] = append(groups[n-1], q)
			continue
		}
		groups = append(groups, []PackQuestion{q})
	}
	pos := rnd.Intn(len(groups) + 1)
	groups = slices.Insert(groups, pos, []PackQuestion{bonus})

	out := make([]PackQuestion, 0, len(t.Questions)+1)
	rung := 0
	for _, grp := range groups {
		sum := 0
		for i := range grp {
			if rung+i < len(ladder) {
				sum += ladder[rung+i]
			} else if len(ladder) > 0 {
				sum += ladder[len(ladder)-1]
			}
		}
		price := int(math.Round(float64(sum)/float64(len(grp))/50)) * 50
		for _, q := range grp {
			q.Price = price
			out = append(out, q)
		}
		rung += len(grp)
	}
	t.Questions = out
}

// layoutModifiers раскидывает модификаторы заново под конкретную партию: один
// и тот же пак каждый раз даёт другую доску. Вопросы с одновременным
// вводом ответа из .siq сохраняют свой режим.
func (g *Game) layoutModifiers(seed int64) {
	rnd := mrand.New(mrand.NewSource(seed))
	g.layoutSeed = seed

	// Механика ввода ответа из пака имеет приоритет над случайными модификаторами.
	g.pack = Pack{Name: g.srcPack.Name, FixedPrices: g.srcPack.FixedPrices}
	for _, rd := range g.srcPack.Rounds {
		or := PackRound{Name: rd.Name, Final: rd.Final}
		for _, t := range rd.Themes {
			ot := PackTheme{Name: t.Name, Questions: append([]PackQuestion(nil), t.Questions...)}
			for qi := range ot.Questions {
				q := &ot.Questions[qi]
				q.Modifier = ""
				if q.interactive() || q.ForAll {
					q.Modifier = "allPlay"
				}
			}
			or.Themes = append(or.Themes, ot)
		}
		g.pack.Rounds = append(g.pack.Rounds, or)
	}

	firstBoard := -1
	var boards []int
	for ri, rd := range g.pack.Rounds {
		if rd.Final {
			continue
		}
		if firstBoard < 0 {
			firstBoard = ri
		} else {
			boards = append(boards, ri)
		}
	}

	// Первый раунд: по одной бонусной клетке на тему, бонусы не повторяются.
	if firstBoard >= 0 {
		rd := &g.pack.Rounds[firstBoard]
		ladder := roundLadder(*rd)
		pool := append([]bonusCell(nil), bonusCells...)
		rnd.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
		for ti := range rd.Themes {
			if ti >= len(pool) {
				break // тем больше, чем бонусов — остальные остаются чистыми
			}
			insertBonusCell(&rd.Themes[ti], pool[ti], rnd, ladder, g.pack.FixedPrices)
		}
	}

	// Остальные раунды: короткие темы добиваются бонусной клеткой, прочие
	// получают по одному накладываемому модификатору.
	for i, ri := range boards {
		plan := overlayPlan[len(overlayPlan)-1]
		if i < len(overlayPlan) {
			plan = overlayPlan[i]
		}
		rd := &g.pack.Rounds[ri]
		ladder := roundLadder(*rd)
		maxN := 0
		for _, t := range rd.Themes {
			if len(t.Questions) > maxN {
				maxN = len(t.Questions)
			}
		}
		// Тема короче раунда — вместо недостающего вопроса встаёт бонус: столбцы
		// выравниваются, а дорисовывать контент под чужую тему не приходится.
		filled := map[int]bool{}
		for ti := range rd.Themes {
			t := &rd.Themes[ti]
			for len(t.Questions) < maxN {
				insertBonusCell(t, bonusCells[rnd.Intn(len(bonusCells))], rnd, ladder, g.pack.FixedPrices)
				filled[ti] = true
			}
		}

		var free []int
		for _, ti := range rnd.Perm(len(rd.Themes)) {
			hasAllPlay := slices.ContainsFunc(rd.Themes[ti].Questions, func(q PackQuestion) bool {
				return q.Modifier == "allPlay"
			})
			if !filled[ti] && !hasAllPlay {
				free = append(free, ti)
			}
		}
		for k, mod := range plan {
			if k >= len(free) {
				break // добитым темам второй модификатор не даём
			}
			t := &rd.Themes[free[k]]
			if len(t.Questions) == 0 {
				continue
			}
			lo, hi := modifierWindow(mod, len(t.Questions))
			if lo > hi {
				lo = hi
			}
			t.Questions[lo+rnd.Intn(hi-lo+1)].Modifier = mod
		}
	}
}

// ---------- Модификаторы ----------

func (g *Game) assignQuestion(id string) {
	c := g.current
	if c == nil || c.Modifier != "catInBag" || c.Phase != "shown" {
		return
	}
	if _, ok := g.byID[id]; !ok {
		return
	}
	c.BuzzedBy = id
	c.BuzzOpen = false
	c.Phase = "answering"
	g.runTimer(g.duration(g.answerMs))
}

func (g *Game) openAllPlay() {
	c := g.current
	if c == nil || c.Modifier != "allPlay" || c.Phase != "shown" {
		return
	}
	c.Phase = "allAnswering"
	g.runTimer(g.duration(g.answerMs))
}

func (g *Game) roundAnswer(id, text string) bool {
	c := g.current
	if c == nil || c.Modifier != "allPlay" || c.Phase != "allAnswering" || c.SubmissionID != "" {
		return false
	}
	if _, ok := g.byID[id]; !ok {
		return false
	}
	if len(text) > 200 {
		text = text[:200]
	}
	c.Answers[id] = text
	return true
}

func (g *Game) startAllJudging() {
	c := g.current
	if c == nil || c.Modifier != "allPlay" || c.Phase != "allAnswering" {
		return
	}
	if c.SubmissionID != "" {
		g.reveal()
		return
	}
	g.clearTimer()
	c.Phase = "allJudging"
	c.Media = nil
}

func (g *Game) judgeAllPlay(id string, correct, double bool) {
	c := g.current
	if c == nil || c.Modifier != "allPlay" || c.Phase != "allJudging" {
		return
	}
	p := g.byID[id]
	if p == nil {
		return
	}
	price := g.getQuestion(c.R, c.Th, c.Q).Price
	if c.Multipliers == nil {
		c.Multipliers = make(map[string]int)
	}
	prev := c.Results[id]
	if prev == "right" {
		p.Score -= price * c.Multipliers[id]
	} else if prev == "wrong" {
		p.Score += price
	}
	if correct {
		c.Multipliers[id] = multiplier(double)
		p.Score += price * c.Multipliers[id]
		c.Results[id] = "right"
	} else {
		p.Score -= price
		c.Results[id] = "wrong"
	}
}

func (g *Game) flipScore(id string) {
	c := g.current
	if c == nil || c.Modifier != "plusMinus" || c.Phase != "shown" {
		return
	}
	p := g.byID[id]
	if p == nil {
		return
	}
	p.Score = -p.Score
	g.clearTimer()
	g.showAnswer(c)
	g.taken[qkey(c.R, c.Th, c.Q)] = true
}

func (g *Game) grantPoints(id string, amount int) {
	c := g.current
	if c == nil || c.Modifier != "askPoints" || c.Phase != "shown" {
		return
	}
	p := g.byID[id]
	if p == nil {
		return
	}
	p.Score += amount
	g.clearTimer()
	g.showAnswer(c)
	g.taken[qkey(c.R, c.Th, c.Q)] = true
}

// grantGift отдаёт номинал клетки выбранному игроку — стандартный «вопрос с
// секретом без вопроса». Сам вопрос не задаётся.
func (g *Game) grantGift(id string) {
	c := g.current
	if c == nil || c.Modifier != "gift" || c.Phase != "shown" {
		return
	}
	p := g.byID[id]
	if p == nil {
		return
	}
	if q := g.getQuestion(c.R, c.Th, c.Q); q != nil {
		p.Score += q.Price
	}
	g.clearTimer()
	g.showAnswer(c)
	g.taken[qkey(c.R, c.Th, c.Q)] = true
}

// swapScores меняет счета двух игроков местами.
func (g *Game) swapScores(aID, bID string) {
	c := g.current
	if c == nil || c.Modifier != "swapScore" || c.Phase != "shown" {
		return
	}
	a, b := g.byID[aID], g.byID[bID]
	if a == nil || b == nil || a == b {
		return
	}
	a.Score, b.Score = b.Score, a.Score
	g.clearTimer()
	g.showAnswer(c)
	g.taken[qkey(c.R, c.Th, c.Q)] = true
}

// grantImmunity выдаёт игроку щит: ближайший неверный ответ не штрафуется.
// Иммунитет держится до использования и сбрасывается со сменой раунда.
func (g *Game) grantImmunity(id string) {
	c := g.current
	if c == nil || c.Modifier != "immunity" || c.Phase != "shown" {
		return
	}
	if _, ok := g.byID[id]; !ok {
		return
	}
	g.immunity[id] = true
	g.clearTimer()
	g.showAnswer(c)
	g.taken[qkey(c.R, c.Th, c.Q)] = true
}

// resolveAuction завершает торги аукциона: ведущий указывает победителя и его
// ставку, после чего игрок отвечает один (верно +ставка / неверно −ставка).
func (g *Game) resolveAuction(id string, amount int) {
	c := g.current
	if c == nil || c.Modifier != "stake" || c.Phase != "shown" {
		return
	}
	if _, ok := g.byID[id]; !ok {
		return
	}
	if amount < 0 {
		amount = 0
	}
	c.Stake = amount
	c.BuzzedBy = id
	c.BuzzOpen = false
	c.Phase = "answering"
	g.runTimer(g.duration(g.answerMs))
}

// ---------- Финал ----------

func (g *Game) isFinalRound(i int) bool {
	return i >= 0 && i < len(g.pack.Rounds) && g.pack.Rounds[i].Final
}

func (g *Game) finalThemes() []PackTheme {
	if g.roundIndex < 0 || g.roundIndex >= len(g.pack.Rounds) {
		return nil
	}
	return g.pack.Rounds[g.roundIndex].Themes
}

func (g *Game) startFinal() {
	single := len(g.finalThemes()) <= 1
	phase := "themeSelect"
	if single {
		phase = "wager"
	}
	g.final = &Final{
		Phase: phase, Eliminated: map[int]bool{},
		Wagers: map[string]int{}, Answers: map[string]string{}, Results: map[string]string{},
	}
}

func (g *Game) resetFinal() {
	if g.isFinalRound(g.roundIndex) {
		g.startFinal()
	}
}

func (g *Game) activeThemeIndex() int {
	if g.final == nil {
		return -1
	}
	themes := g.finalThemes()
	for i := range themes {
		if !g.final.Eliminated[i] {
			return i
		}
	}
	return -1
}

func (g *Game) eliminateTheme(th int) {
	f := g.final
	if f == nil || f.Phase != "themeSelect" {
		return
	}
	total := len(g.finalThemes())
	if th < 0 || th >= total || f.Eliminated[th] {
		return
	}
	if len(f.Eliminated) >= total-1 {
		return
	}
	f.Eliminated[th] = true
	if len(f.Eliminated) == total-1 {
		f.Phase = "wager"
	}
}

func (g *Game) wager(id string, amount int) bool {
	f := g.final
	if f == nil || f.Phase != "wager" {
		return false
	}
	p := g.byID[id]
	if p == nil {
		return false
	}
	max := p.Score
	if max < 0 {
		max = 0
	}
	if amount < 0 {
		amount = 0
	}
	if amount > max {
		amount = max
	}
	f.Wagers[id] = amount
	return true
}

func (g *Game) revealFinalQuestion() {
	f := g.final
	if f == nil || f.Phase != "wager" {
		return
	}
	f.Phase = "question"
	f.Media = newPlayback(g.getQuestion(g.roundIndex, g.activeThemeIndex(), 0), false)
}

func (g *Game) finalAnswer(id, text string) bool {
	f := g.final
	if f == nil || f.Phase != "question" {
		return false
	}
	if _, ok := g.byID[id]; !ok {
		return false
	}
	if len(text) > 200 {
		text = text[:200]
	}
	f.Answers[id] = text
	return true
}

func (g *Game) toJudging() {
	f := g.final
	if f == nil || f.Phase != "question" {
		return
	}
	f.Phase = "judging"
	f.Media = nil
}

func (g *Game) judgeFinal(id string, correct bool) {
	f := g.final
	if f == nil || f.Phase != "judging" {
		return
	}
	p := g.byID[id]
	if p == nil {
		return
	}
	prev := f.Results[id]
	w := f.Wagers[id]
	if prev == "right" {
		p.Score -= w
	} else if prev == "wrong" {
		p.Score += w
	}
	if correct {
		p.Score += w
		f.Results[id] = "right"
	} else {
		p.Score -= w
		f.Results[id] = "wrong"
	}
}

func (g *Game) revealFinalAnswer() {
	if g.final == nil {
		return
	}
	g.final.Phase = "done"
	g.final.Media = newPlayback(g.getQuestion(g.roundIndex, g.activeThemeIndex(), 0), true)
}

// ---------- Сборка состояния (JSON) ----------

type OutRound struct {
	Name  string `json:"name"`
	Final bool   `json:"final"`
}
type OutCell struct {
	Price int  `json:"price"`
	Taken bool `json:"taken"`
}
type OutTheme struct {
	Name  string    `json:"name"`
	Cells []OutCell `json:"cells"`
}
type OutPlayer struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Score     int    `json:"score"`
	Connected bool   `json:"connected"`
	Locked    bool   `json:"locked"`
	Approx    bool   `json:"approx"`
	Immunity  bool   `json:"immunity"`
}
type OutBuzzedBy struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type OutTimer struct {
	Running     bool  `json:"running"`
	RemainingMs int64 `json:"remainingMs"`
}
type OutAnswerer struct {
	Point           *Point  `json:"point,omitempty"`
	Multiplier      int     `json:"multiplier,omitempty"`
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	AnswerSubmitted bool    `json:"answerSubmitted"`
	Answer          *string `json:"answer,omitempty"`
	Result          *string `json:"result,omitempty"`
}
type OutCurrent struct {
	Images       []string         `json:"images,omitempty"`
	Videos       []string         `json:"videos,omitempty"`
	Options      []siqpack.Option `json:"options,omitempty"`
	SubmissionID string           `json:"submissionId,omitempty"`
	IsPoint      bool             `json:"isPoint,omitempty"`
	Target       *Target          `json:"target,omitempty"`
	Comments     string           `json:"comments,omitempty"`
	AnswerImages []string         `json:"answerImages,omitempty"`
	R            int              `json:"r"`
	Th           int              `json:"th"`
	Q            int              `json:"q"`
	Theme        string           `json:"theme"`
	Price        int              `json:"price"`
	Text         string           `json:"text,omitempty"`
	Image        string           `json:"image,omitempty"`
	Audio        string           `json:"audio,omitempty"`
	Video        string           `json:"video,omitempty"`
	Phase        string           `json:"phase"`
	BuzzOpen     bool             `json:"buzzOpen"`
	BuzzedBy     *OutBuzzedBy     `json:"buzzedBy"`
	Answer       string           `json:"answer,omitempty"`
	AnswerImage  string           `json:"answerImage,omitempty"`
	AnswerAudio  string           `json:"answerAudio,omitempty"`
	AnswerVideo  string           `json:"answerVideo,omitempty"`
	Timer        *OutTimer        `json:"timer"`
	Modifier     string           `json:"modifier,omitempty"`
	Stake        int              `json:"stake,omitempty"`
	Answerers    []OutAnswerer    `json:"answerers,omitempty"`
}
type OutFinalTheme struct {
	Name       string `json:"name"`
	Eliminated bool   `json:"eliminated"`
}
type OutFinalPlayer struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	Score           int     `json:"score"`
	WagerSubmitted  bool    `json:"wagerSubmitted"`
	AnswerSubmitted bool    `json:"answerSubmitted"`
	Wager           *int    `json:"wager,omitempty"`
	Answer          *string `json:"answer,omitempty"`
	Result          *string `json:"result,omitempty"`
}
type OutFinal struct {
	Video        string           `json:"video,omitempty"`
	AnswerVideo  string           `json:"answerVideo,omitempty"`
	AnswerImages []string         `json:"answerImages,omitempty"`
	Phase        string           `json:"phase"`
	Themes       []OutFinalTheme  `json:"themes"`
	ActiveTheme  *string          `json:"activeTheme"`
	Text         string           `json:"text,omitempty"`
	Image        string           `json:"image,omitempty"`
	Answer       string           `json:"answer,omitempty"`
	Players      []OutFinalPlayer `json:"players"`
	MyMaxWager   *int             `json:"myMaxWager"`
	MyWager      *int             `json:"myWager"`
}
type OutState struct {
	Started         bool           `json:"started"`
	Intro           *ThemeSlide    `json:"intro,omitempty"`
	ScreenConnected bool           `json:"screenConnected,omitempty"`
	Playback        *Playback      `json:"playback,omitempty"`
	Sound           *SoundSettings `json:"sound,omitempty"`
	WinterMusic     bool           `json:"winterMusic,omitempty"`
	PackName        string         `json:"packName"`
	RoundIndex      int            `json:"roundIndex"`
	RoundName       string         `json:"roundName"`
	Rounds          []OutRound     `json:"rounds"`
	Board           []OutTheme     `json:"board"`
	Players         []OutPlayer    `json:"players"`
	Current         *OutCurrent    `json:"current"`
	Final           *OutFinal      `json:"final"`
}

func strPtr(s string) *string { return &s }
func intPtr(i int) *int       { return &i }

func (g *Game) buildState(isHost bool, viewerID string) OutState {
	players := make([]OutPlayer, 0, len(g.players))
	for _, p := range g.players {
		locked := false
		if g.current != nil {
			locked = g.current.Locked[p.ID]
		}
		players = append(players, OutPlayer{
			ID: p.ID, Name: p.Name, Score: p.Score, Connected: p.Connected,
			Locked: locked, Approx: g.approx[p.ID], Immunity: g.immunity[p.ID],
		})
	}

	st := OutState{
		Started:     g.started,
		WinterMusic: g.winterMusic,
		PackName:    g.pack.Name, RoundIndex: g.roundIndex,
		Rounds: []OutRound{}, Players: players, Board: []OutTheme{},
	}
	if isHost || viewerID == "" {
		st.Playback = g.playback()
		st.Sound = &g.sound
	}
	if isHost {
		for conn := range g.conns {
			if conn.role == "screen" {
				st.ScreenConnected = true
				break
			}
		}
	}
	if !g.started {
		return st
	}
	if len(g.intro) > 0 {
		st.Intro = &g.intro[0]
		return st
	}
	if g.roundIndex < len(g.pack.Rounds) {
		st.RoundName = g.pack.Rounds[g.roundIndex].Name
	}
	for _, r := range g.pack.Rounds {
		st.Rounds = append(st.Rounds, OutRound{Name: r.Name, Final: r.Final})
	}
	if g.final != nil {
		f := g.buildFinal(isHost, viewerID)
		st.Final = &f
	} else {
		st.Board = g.buildBoard()
		st.Current = g.buildCurrent(isHost, viewerID)
	}
	return st
}

func (g *Game) buildBoard() []OutTheme {
	if g.roundIndex >= len(g.pack.Rounds) {
		return []OutTheme{}
	}
	rd := g.pack.Rounds[g.roundIndex]
	out := make([]OutTheme, 0, len(rd.Themes))
	for th, theme := range rd.Themes {
		cells := make([]OutCell, 0, len(theme.Questions))
		for q, question := range theme.Questions {
			cells = append(cells, OutCell{Price: question.Price, Taken: g.taken[qkey(g.roundIndex, th, q)]})
		}
		out = append(out, OutTheme{Name: theme.Name, Cells: cells})
	}
	return out
}

func (g *Game) buildCurrent(isHost bool, viewerID string) *OutCurrent {
	c := g.current
	if c == nil {
		return nil
	}
	question := g.getQuestion(c.R, c.Th, c.Q)
	revealed := c.Phase == "answer"
	showAnswer := isHost || revealed

	oc := &OutCurrent{
		Images: question.Images, Videos: question.Videos,
		Options:      question.Options,
		SubmissionID: c.SubmissionID,
		IsPoint:      question.Target != nil,
		R:            c.R, Th: c.Th, Q: c.Q,
		Theme: g.pack.Rounds[c.R].Themes[c.Th].Name, Price: question.Price,
		Text: question.Text, Image: question.Image, Audio: question.Audio, Video: question.Video,
		Phase: c.Phase, BuzzOpen: c.BuzzOpen, Modifier: c.Modifier, Stake: c.Stake,
	}
	if c.BuzzedBy != "" {
		if p := g.byID[c.BuzzedBy]; p != nil {
			oc.BuzzedBy = &OutBuzzedBy{ID: p.ID, Name: p.Name}
		}
	}
	if showAnswer {
		oc.Target = question.Target
		oc.AnswerImages = question.AnswerImages
		oc.Answer = question.Answer
		oc.AnswerImage = question.AnswerImage
		oc.AnswerAudio = question.AnswerAudio
		oc.AnswerVideo = question.AnswerVideo
	}
	if isHost {
		oc.Comments = question.Comments
	}
	if c.TimerEndsAt != 0 {
		r := c.TimerEndsAt - nowMs()
		if r < 0 {
			r = 0
		}
		oc.Timer = &OutTimer{Running: true, RemainingMs: r}
	} else if !c.WaitingForMedia && c.TimerRemainingMs >= 0 && c.Phase != "answer" {
		oc.Timer = &OutTimer{Running: false, RemainingMs: c.TimerRemainingMs}
	}
	if c.Modifier == "allPlay" {
		showAll := isHost || revealed
		ans := make([]OutAnswerer, 0, len(g.players))
		for _, p := range g.players {
			e := OutAnswerer{ID: p.ID, Name: p.Name, AnswerSubmitted: false}
			if _, ok := c.Answers[p.ID]; ok {
				e.AnswerSubmitted = true
			}
			if showAll || (question.interactive() && viewerID == p.ID) {
				if a, ok := c.Answers[p.ID]; ok {
					if point, ok := c.Points[p.ID]; ok {
						e.Point = &point
					} else {
						if len(question.Options) > 0 {
							a = question.optionLabel(a)
						}
						e.Answer = strPtr(a)
					}
				}
				if r, ok := c.Results[p.ID]; ok {
					e.Result = strPtr(r)
					if r == "right" {
						e.Multiplier = c.Multipliers[p.ID]
					}
				}
			}
			ans = append(ans, e)
		}
		oc.Answerers = ans
	}
	return oc
}

func (g *Game) buildFinal(isHost bool, viewerID string) OutFinal {
	f := g.final
	themes := g.finalThemes()
	done := f.Phase == "done"
	activeIdx := g.activeThemeIndex()
	showQuestion := f.Phase == "question" || f.Phase == "judging" || done
	revealInfo := isHost || done

	var activeQuestion *PackQuestion
	if activeIdx >= 0 && len(themes[activeIdx].Questions) > 0 {
		activeQuestion = &themes[activeIdx].Questions[0]
	}

	outThemes := make([]OutFinalTheme, len(themes))
	for i, t := range themes {
		outThemes[i] = OutFinalTheme{Name: t.Name, Eliminated: f.Eliminated[i]}
	}

	players := make([]OutFinalPlayer, 0, len(g.players))
	for _, p := range g.players {
		fp := OutFinalPlayer{
			ID: p.ID, Name: p.Name, Score: p.Score,
			WagerSubmitted: false, AnswerSubmitted: false,
		}
		if _, ok := f.Wagers[p.ID]; ok {
			fp.WagerSubmitted = true
		}
		if _, ok := f.Answers[p.ID]; ok {
			fp.AnswerSubmitted = true
		}
		if revealInfo {
			fp.Wager = intPtr(f.Wagers[p.ID])
			if a, ok := f.Answers[p.ID]; ok {
				fp.Answer = strPtr(a)
			}
			if r, ok := f.Results[p.ID]; ok {
				fp.Result = strPtr(r)
			} else {
				fp.Result = nil
			}
		}
		players = append(players, fp)
	}

	out := OutFinal{Phase: f.Phase, Themes: outThemes, Players: players}
	if activeIdx >= 0 {
		out.ActiveTheme = strPtr(themes[activeIdx].Name)
	}
	if showQuestion && activeQuestion != nil {
		out.Text = activeQuestion.Text
		out.Image = activeQuestion.Image
		out.Video = activeQuestion.Video
		if isHost || done {
			out.Answer = activeQuestion.Answer
		}
		if done {
			out.AnswerVideo = activeQuestion.AnswerVideo
			out.AnswerImages = activeQuestion.AnswerImages
		}
	}
	if p := g.byID[viewerID]; p != nil {
		m := p.Score
		if m < 0 {
			m = 0
		}
		out.MyMaxWager = intPtr(m)
		if w, ok := f.Wagers[viewerID]; ok {
			out.MyWager = intPtr(w)
		}
	}
	return out
}

// ---------- Соединения / рассылка ----------

func (g *Game) send(c *Conn, v interface{}) {
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	c.ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
	c.ws.WriteMessage(websocket.TextMessage, data)
}

func (g *Game) sendState(c *Conn) {
	st := g.buildState(c.role == "host", c.playerID)
	g.send(c, map[string]interface{}{"t": "state", "state": st})
}

func (g *Game) broadcast() {
	for c := range g.conns {
		if c.role == "" {
			continue
		}
		g.sendState(c)
	}
}

// ---------- Обработка сообщений ----------

type inAction struct {
	MediaID  string        `json:"mediaId"`
	Command  string        `json:"command"`
	Sound    SoundSettings `json:"sound"`
	Double   bool          `json:"double"`
	A        string        `json:"a"`
	R        int           `json:"r"`
	Th       int           `json:"th"`
	Q        int           `json:"q"`
	Index    int           `json:"index"`
	PlayerID string        `json:"playerId"`
	AID      string        `json:"aId"` // обмен счётом: первый игрок
	BID      string        `json:"bId"` // обмен счётом: второй игрок
	Delta    int           `json:"delta"`
	Value    int           `json:"value"`
	Amount   int           `json:"amount"`
	Correct  bool          `json:"correct"`
}

type inMsg struct {
	MediaID      string          `json:"mediaId"`
	Event        string          `json:"event"`
	SubmissionID string          `json:"submissionId"`
	Choice       string          `json:"choice"`
	X            *float64        `json:"x"`
	Y            *float64        `json:"y"`
	T            string          `json:"t"`
	HostKey      string          `json:"hostKey"`
	Name         string          `json:"name"`
	PlayerID     string          `json:"playerId"`
	Amount       int             `json:"amount"`
	Text         string          `json:"text"`
	Action       json.RawMessage `json:"action"`
}

func (g *Game) handle(c *Conn, raw []byte) {
	var m inMsg
	if json.Unmarshal(raw, &m) != nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()

	playing := g.started && len(g.intro) == 0
	if !playing && m.T != "host" && m.T != "joinHost" && m.T != "joinPlayer" && m.T != "joinScreen" {
		return
	}
	switch m.T {
	case "joinHost":
		if m.HostKey != g.hostKey {
			g.send(c, map[string]interface{}{"t": "error", "message": "Неверный ключ ведущего"})
			return
		}
		if g.hostConn != nil && g.hostConn != c {
			g.send(g.hostConn, map[string]interface{}{"t": "error", "message": "Подключился другой ведущий"})
			g.hostConn.ws.Close()
		}
		g.hostConn = c
		c.role = "host"
		g.send(c, map[string]interface{}{"t": "welcome", "you": map[string]string{
			"id": "host", "role": "host", "name": "Ведущий", "lanIP": joinIP(localIPs()),
		}})
		g.broadcast()

	case "joinScreen":
		if m.HostKey != g.hostKey {
			g.send(c, map[string]interface{}{"t": "error", "message": "Неверный ключ ведущего"})
			return
		}
		c.role = "screen"
		g.send(c, map[string]interface{}{"t": "welcome", "you": map[string]string{
			"id": "screen", "role": "screen", "name": "Экран", "lanIP": joinIP(localIPs()),
		}})
		g.sendState(c)
		if g.hostConn != nil {
			g.sendState(g.hostConn)
		}

	case "joinPlayer":
		p := g.addOrReconnect(m.Name, m.PlayerID)
		c.role = "player"
		c.playerID = p.ID
		g.send(c, map[string]interface{}{"t": "welcome", "you": map[string]string{"id": p.ID, "role": "player", "name": p.Name}})
		g.broadcast()

	case "buzz":
		if c.role != "player" || c.playerID == "" {
			return
		}
		ok := g.buzz(c.playerID)
		g.send(c, map[string]interface{}{"t": "buzzResult", "ok": ok})
		if ok {
			g.broadcast()
		}

	case "wager":
		if c.role != "player" || c.playerID == "" {
			return
		}
		if g.wager(c.playerID, m.Amount) {
			g.broadcast()
		}

	case "finalAnswer":
		if c.role != "player" || c.playerID == "" {
			return
		}
		if g.finalAnswer(c.playerID, m.Text) {
			g.broadcast()
		}

	case "interactiveAnswer":
		if c.role == "player" && g.submitInteractive(c.playerID, m.SubmissionID, m.Choice, m.X, m.Y) {
			g.broadcast()
		}
	case "roundAnswer":
		if c.role != "player" || c.playerID == "" {
			return
		}
		if g.roundAnswer(c.playerID, m.Text) {
			g.broadcast()
		}

	case "mediaEvent":
		if c.role == "screen" && g.screenEvent(m.MediaID, m.Event) {
			g.broadcast()
		}
	case "host":
		if c.role != "host" {
			return
		}
		var a inAction
		if json.Unmarshal(m.Action, &a) != nil {
			return
		}
		if !playing {
			switch a.A {
			case "startGame", "skipIntro", "resetGame", "shutdown", "kick", "sound":
			default:
				return
			}
		}
		switch a.A {
		case "startGame":
			g.startGame()
		case "skipIntro":
			g.intro = nil
		case "media":
			g.controlMedia(a)
		case "sound":
			if a.Sound.valid() {
				g.sound = a.Sound
			}
		case "pick":
			g.pick(a.R, a.Th, a.Q)
		case "openBuzzer":
			g.openBuzzer()
		case "accept":
			g.accept(a.Double)
		case "reject":
			g.reject()
		case "reveal":
			g.reveal()
		case "close":
			g.closeQuestion()
		case "resetBuzzer":
			g.resetBuzzer()
		case "adjustScore":
			g.adjustScore(a.PlayerID, a.Delta)
		case "setScore":
			g.setScore(a.PlayerID, a.Value)
		case "gotoRound":
			g.gotoRound(a.Index)
		case "resetGame":
			g.resetGame()
		case "shutdown":
			g.shutdown()
		case "kick":
			g.kick(a.PlayerID)
		case "assignQuestion":
			g.assignQuestion(a.PlayerID)
		case "openAllPlay":
			g.openAllPlay()
		case "startAllJudging":
			g.startAllJudging()
		case "judgeAllPlay":
			g.judgeAllPlay(a.PlayerID, a.Correct, a.Double)
		case "flipScore":
			g.flipScore(a.PlayerID)
		case "grantPoints":
			g.grantPoints(a.PlayerID, a.Amount)
		case "grantGift":
			g.grantGift(a.PlayerID)
		case "swapScores":
			g.swapScores(a.AID, a.BID)
		case "grantImmunity":
			g.grantImmunity(a.PlayerID)
		case "resolveAuction":
			g.resolveAuction(a.PlayerID, a.Amount)
		case "eliminateTheme":
			g.eliminateTheme(a.Th)
		case "revealFinalQuestion":
			g.revealFinalQuestion()
		case "toJudging":
			g.toJudging()
		case "judgeFinal":
			g.judgeFinal(a.PlayerID, a.Correct)
		case "revealFinalAnswer":
			g.revealFinalAnswer()
		case "resetFinal":
			g.resetFinal()
		}
		g.broadcast()
	}
}

// ---------- HTTP + WebSocket ----------

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

func (g *Game) handleWS(w http.ResponseWriter, r *http.Request) {
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	c := &Conn{ws: ws}
	g.mu.Lock()
	g.conns[c] = true
	g.mu.Unlock()

	defer func() {
		g.mu.Lock()
		delete(g.conns, c)
		if c.role == "host" && g.hostConn == c {
			g.hostConn = nil
		}
		if c.role == "player" && c.playerID != "" {
			if p := g.byID[c.playerID]; p != nil {
				// При перезагрузке телефона новое соединение иногда приходит раньше,
				// чем заканчивается обработка закрытия старого.
				p.Connected = false
				for other := range g.conns {
					if other.role == "player" && other.playerID == p.ID {
						p.Connected = true
						break
					}
				}
			}
		}
		g.broadcast()
		g.mu.Unlock()
		ws.Close()
	}()

	for {
		_, data, err := ws.ReadMessage()
		if err != nil {
			return
		}
		g.handle(c, data)
	}
}

// Для табло на localhost предпочитаем адрес домашней сети адресам VPN
// и отключённых адаптеров. При входе по сети табло использует свой URL.
func joinIP(addrs []string) string {
	var fallback string
	for _, addr := range addrs {
		ip := net.ParseIP(addr)
		if ip.To4() == nil || !ip.IsGlobalUnicast() {
			continue
		}
		if strings.HasPrefix(addr, "192.168.") {
			return addr
		}
		if fallback == "" || (ip.IsPrivate() && !net.ParseIP(fallback).IsPrivate()) {
			fallback = addr
		}
	}
	return fallback
}

func localIPs() []string {
	var out []string
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok && !ipn.IP.IsLoopback() {
			if ip4 := ipn.IP.To4(); ip4 != nil {
				out = append(out, ip4.String())
			}
		}
	}
	return out
}

// adaptSiq maps a parsed .siq into the engine's Pack model and an in-memory
// media store keyed by ASCII-safe ids (m0001.jpg…) referenced from questions.
func adaptSiq(pkg *siqpack.Package) (Pack, map[string][]byte) {
	media := map[string][]byte{}
	idByRef := map[string]string{}
	// Идентификатор медиа — контент-адресный (хеш байтов файла), а не порядковый
	// номер. Так один и тот же файл всегда получает один и тот же URL независимо
	// от порядка извлечения и пересборок пака — и кеш браузера остаётся валиден
	// (иначе смена нумерации показывала бы чужие картинки из кеша).
	reg := func(ref string) string {
		if ref == "" {
			return ""
		}
		if id, ok := idByRef[ref]; ok {
			return id
		}
		b, err := pkg.Media(ref)
		if err != nil {
			return "" // missing media -> no reference
		}
		sum := sha256.Sum256(b)
		id := "m" + hex.EncodeToString(sum[:8]) + strings.ToLower(path.Ext(ref))
		idByRef[ref] = id
		media[id] = b
		return id
	}
	allOf := func(items []siqpack.Item, kind string) []string {
		var ids []string
		for _, it := range items {
			if it.Kind == kind {
				if id := reg(it.Ref); id != "" {
					ids = append(ids, id)
				}
			}
		}
		return ids
	}
	first := func(ids []string) string {
		if len(ids) > 0 {
			return ids[0]
		}
		return ""
	}
	joinText := func(items []siqpack.Item) string {
		var parts []string
		for _, it := range items {
			if it.Kind == "text" && it.Text != "" {
				parts = append(parts, it.Text)
			}
		}
		return strings.Join(parts, "\n")
	}

	var pack Pack
	pack.Name = pkg.Name
	pack.FixedPrices = slices.Contains(pkg.Tags, "Фиксированные цены")
	for _, r := range pkg.Rounds {
		or := PackRound{Name: r.Name, Final: r.Final}
		for _, t := range r.Themes {
			ot := PackTheme{Name: t.Name}
			for _, q := range t.Questions {
				images := allOf(q.Question, "image")
				videos := allOf(q.Question, "video")
				answerImages := allOf(q.Answer, "image")
				pq := PackQuestion{
					Price:        q.Price,
					Text:         joinText(q.Question),
					Image:        first(images),
					Images:       images,
					Audio:        first(allOf(q.Question, "audio")),
					Video:        first(videos),
					Videos:       videos,
					Comments:     q.Comments,
					DurationMs:   int64(q.Duration) * 1000,
					ForAll:       q.Type == "forAll",
					AnswerImage:  first(answerImages),
					AnswerImages: answerImages,
					AnswerAudio:  first(allOf(q.Answer, "audio")),
					AnswerVideo:  first(allOf(q.Answer, "video")),
					Modifier:     mapModifier(q.Type),
				}
				ans := pq.configureAnswer(q)
				if reveal := joinText(q.Answer); reveal != "" {
					if ans != "" {
						ans += "\n" + reveal
					} else {
						ans = reveal
					}
				}
				pq.Answer = ans
				ot.Questions = append(ot.Questions, pq)
			}
			or.Themes = append(or.Themes, ot)
		}
		pack.Rounds = append(pack.Rounds, or)
	}
	return pack, media
}

// mapModifier maps SIQ question types to the engine's modifiers.
func mapModifier(siqType string) string {
	switch siqType {
	case "secret":
		return "catInBag" // Кот в мешке
	case "stake", "stakeAll":
		return "stake" // Аукцион
	case "noRisk":
		return "noRisk" // Без риска
	}
	return ""
}

func countQuestions(p Pack) int {
	n := 0
	for _, r := range p.Rounds {
		for _, t := range r.Themes {
			n += len(t.Questions)
		}
	}
	return n
}

// findPack locates the .siq to play: the file dragged onto the executable
// (first argument), else the PACK env var, else "pack.siq", else the single
// .siq next to the executable or in the working directory.
func findPack() (string, error) {
	if len(os.Args) > 1 && strings.EqualFold(filepath.Ext(os.Args[1]), ".siq") {
		p := os.Args[1]
		if _, err := os.Stat(p); err != nil {
			return "", fmt.Errorf("%s: %v", p, err)
		}
		return p, nil
	}
	if p := os.Getenv("PACK"); p != "" {
		if _, err := os.Stat(p); err != nil {
			return "", fmt.Errorf("PACK=%s: %v", p, err)
		}
		return p, nil
	}
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	if wd, err := os.Getwd(); err == nil {
		dirs = append(dirs, wd)
	}
	for _, d := range dirs {
		cand := filepath.Join(d, "pack.siq")
		if _, err := os.Stat(cand); err == nil {
			return cand, nil
		}
	}
	for _, d := range dirs {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		var siqs []string
		for _, e := range entries {
			if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".siq") {
				siqs = append(siqs, e.Name())
			}
		}
		if len(siqs) == 1 {
			return filepath.Join(d, siqs[0]), nil
		}
		if len(siqs) > 1 {
			sort.Strings(siqs)
			return "", fmt.Errorf("рядом несколько .siq — задайте переменную PACK или назовите нужный pack.siq:\n  %s", strings.Join(siqs, "\n  "))
		}
	}
	return "", fmt.Errorf("не найден .siq: положите пак рядом с svoya-igra.exe (или назовите pack.siq), либо задайте PACK=путь")
}

// Дополнительные версии видео ищем только по идентификаторам текущего пака.
func loadWebM(media map[string][]byte, dir string) {
	for id := range media {
		if path.Ext(id) != ".mp4" {
			continue
		}
		if b, err := os.ReadFile(filepath.Join(dir, id+".webm")); err == nil && len(b) > 0 {
			media[id+".webm"] = b
		}
	}
}

// Версия для телевизоров: звуковая дорожка и листы кадров по одной секунде.
// Отдаём только известные имена файлов для роликов текущего пака.
func tvMediaHandler(media map[string][]byte, dir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, name, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, "/tv/"), "/")
		_, known := media[id]
		index, err := strconv.ParseUint(strings.TrimSuffix(name, ".jpg"), 10, 32)
		sheet := err == nil && name == strconv.FormatUint(index, 10)+".jpg"
		if !ok || !known || path.Ext(id) != ".mp4" || (!sheet && name != "sound.mp3" && name != "frames.json") {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, filepath.Join(dir, id, name))
	}
}

// Браузеры запрашивают начало файла и отдельные фрагменты при перемотке.
// У каждого запроса своя позиция чтения в общих неизменяемых данных.
func mediaHandler(media map[string][]byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/media/")
		b, ok := media[id]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if ct := mediaContentType(id); ct != "" {
			w.Header().Set("Content-Type", ct)
		}
		w.Header().Set("Cache-Control", "public, max-age=3600")
		http.ServeContent(w, r, id, time.Time{}, bytes.NewReader(b))
	}
}

func mediaContentType(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".avif":
		return "image/avif"
	case ".bmp":
		return "image/bmp"
	case ".svg":
		return "image/svg+xml"
	case ".mp3":
		return "audio/mpeg"
	case ".opus", ".ogg":
		return "audio/ogg"
	case ".wav":
		return "audio/wav"
	case ".m4a":
		return "audio/mp4"
	case ".mp4":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".mov":
		return "video/quicktime"
	}
	return ""
}

// Экспортированные паки могут иметь одинаковое название «Отобранный пак».
func isWinterPack(path, title string) bool {
	name := strings.ToLower(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
	if suffix, ok := strings.CutPrefix(name, "ng"); ok && (suffix == "" || strings.IndexByte("0123456789-_ ", suffix[0]) >= 0) {
		return true
	}
	label := name + " " + strings.ToLower(title)
	return strings.Contains(label, "новогод") || strings.Contains(label, "новый год")
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	hostKey := os.Getenv("HOST_KEY")
	if hostKey == "" {
		hostKey = "host"
	}
	buzzSeconds := 30 // время на нажатие кнопки
	if s := os.Getenv("BUZZ_SECONDS"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			buzzSeconds = n
		}
	}
	answerSeconds := 15 // время на ответ после нажатия
	if s := os.Getenv("ANSWER_SECONDS"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			answerSeconds = n
		}
	}

	packPath, err := findPack()
	if err != nil {
		log.Fatal(err)
	}
	pkg, err := siqpack.Open(packPath)
	if err != nil {
		log.Fatal("Ошибка пакета: ", err)
	}
	pack, media := adaptSiq(pkg)
	loadWebM(media, filepath.Join(filepath.Dir(packPath), "_media"))
	log.Printf("Пак: %q — раундов %d, вопросов %d, медиа %d (%s)",
		pack.Name, len(pack.Rounds), countQuestions(pack), len(media), filepath.Base(packPath))
	game := NewGame(pack, int64(buzzSeconds)*1000, int64(answerSeconds)*1000, hostKey)
	game.winterMusic = isWinterPack(packPath, pack.Name)

	// Встроенный фронт
	sub, err := fs.Sub(distFS, "client/dist")
	if err != nil {
		log.Fatal(err)
	}
	fileServer := http.FileServer(http.FS(sub))

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", game.handleWS)
	mux.HandleFunc("/media/", mediaHandler(media))
	mux.HandleFunc("/tv/", tvMediaHandler(media, filepath.Join(filepath.Dir(packPath), "_media", "tv")))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if p != "/" {
			if _, err := fs.Stat(sub, p[1:]); err != nil {
				// SPA fallback
				r.URL.Path = "/"
			}
		}
		fileServer.ServeHTTP(w, r)
	})

	log.Println("\n  СВОЯ ИГРА — сервер запущен")
	log.Printf("  Пак:          %s\n", pack.Name)
	log.Printf("  Ключ ведущего: %s\n", hostKey)
	log.Printf("  Таймеры:      кнопка %d с, ответ %d с\n", buzzSeconds, answerSeconds)
	log.Printf("  Локально:     http://localhost:%s\n", port)
	for _, ip := range localIPs() {
		log.Printf("  По сети:      http://%s:%s\n", ip, port)
	}

	if err := http.ListenAndServe("0.0.0.0:"+port, mux); err != nil {
		log.Fatal(err)
	}
}
