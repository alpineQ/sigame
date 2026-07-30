package main

import (
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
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
	Price       int    `json:"price"`
	Text        string `json:"text"`
	Image       string `json:"image"`
	Audio       string `json:"audio"`
	Video       string `json:"video"`
	Answer      string `json:"answer"`
	AnswerImage string `json:"answerImage"`
	AnswerAudio string `json:"answerAudio"`
	AnswerVideo string `json:"answerVideo"`
	Modifier    string `json:"modifier"`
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
	Name   string      `json:"name"`
	Rounds []PackRound `json:"rounds"`
}

// ---------- Внутреннее состояние ----------

type Player struct {
	ID        string
	Name      string
	Score     int
	Connected bool
}

type Current struct {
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
}

type Final struct {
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
	mu         sync.Mutex
	pack       Pack
	players    []*Player
	byID       map[string]*Player
	taken      map[string]bool
	roundIndex int
	current    *Current
	final      *Final
	approx     map[string]bool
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
		pack:     pack,
		byID:     map[string]*Player{},
		taken:    map[string]bool{},
		approx:   map[string]bool{},
		buzzMs:   buzzMs,
		answerMs: answerMs,
		conns:    map[*Conn]bool{},
		hostKey:  hostKey,
	}
	if g.isFinalRound(0) {
		g.startFinal()
	}
	return g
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
		c.Phase = "allJudging"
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
	c.Phase = "answer"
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
		R: r, Th: th, Q: q, Phase: "shown", BuzzOpen: false, BuzzedBy: "",
		Locked: map[string]bool{}, TimerEndsAt: 0, TimerRemainingMs: -1, BuzzRemainingMs: -1,
		Modifier: question.Modifier, Answers: map[string]string{}, Results: map[string]string{},
	}
	if g.current.Modifier == "" || g.current.Modifier == "noRisk" {
		g.openBuzzer() // «Без риска» играется через кнопку, просто без штрафа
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
	if g.current == nil {
		return
	}
	g.current.BuzzOpen = true
	g.current.BuzzedBy = ""
	g.current.Phase = "buzzer"
	g.current.BuzzRemainingMs = g.buzzMs
	g.runTimer(g.buzzMs)
}

func (g *Game) resetBuzzer() {
	if g.current == nil {
		return
	}
	g.clearTimer()
	g.current.BuzzOpen = false
	g.current.BuzzedBy = ""
	g.current.Locked = map[string]bool{}
	g.current.TimerRemainingMs = -1
	g.current.Phase = "shown"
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
	g.runTimer(g.answerMs)
	return true
}

func (g *Game) accept() {
	c := g.current
	if c == nil || c.BuzzedBy == "" {
		return
	}
	g.clearTimer()
	if p := g.byID[c.BuzzedBy]; p != nil {
		p.Score += g.answerValue(c)
	}
	g.taken[qkey(c.R, c.Th, c.Q)] = true
	c.Phase = "answer"
	c.BuzzOpen = false
}

func (g *Game) reject() {
	c := g.current
	if c == nil || c.BuzzedBy == "" {
		return
	}
	penalty := g.answerValue(c)
	if c.Modifier == "noRisk" {
		penalty = 0 // «Без риска» — неверный ответ ничего не стоит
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
		c.Phase = "answer"
		g.taken[qkey(c.R, c.Th, c.Q)] = true
		return
	}

	c.BuzzOpen = true
	c.Phase = "buzzer"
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
	g.taken[qkey(c.R, c.Th, c.Q)] = true
	c.Phase = "answer"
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
	if g.isFinalRound(index) {
		g.startFinal()
	} else {
		g.final = nil
	}
}

func (g *Game) resetGame() {
	g.clearTimer()
	g.taken = map[string]bool{}
	g.approx = map[string]bool{}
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
	g.runTimer(g.answerMs)
}

func (g *Game) openAllPlay() {
	c := g.current
	if c == nil || c.Modifier != "allPlay" || c.Phase != "shown" {
		return
	}
	c.Phase = "allAnswering"
	g.runTimer(g.answerMs)
}

func (g *Game) roundAnswer(id, text string) bool {
	c := g.current
	if c == nil || c.Modifier != "allPlay" || c.Phase != "allAnswering" {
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
	g.clearTimer()
	c.Phase = "allJudging"
}

func (g *Game) judgeAllPlay(id string, correct bool) {
	c := g.current
	if c == nil || c.Modifier != "allPlay" || c.Phase != "allJudging" {
		return
	}
	p := g.byID[id]
	if p == nil {
		return
	}
	price := g.getQuestion(c.R, c.Th, c.Q).Price
	prev := c.Results[id]
	if prev == "right" {
		p.Score -= price
	} else if prev == "wrong" {
		p.Score += price
	}
	if correct {
		p.Score += price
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
	c.Phase = "answer"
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
	c.Phase = "answer"
	g.taken[qkey(c.R, c.Th, c.Q)] = true
}

func (g *Game) setApprox(id string) {
	c := g.current
	if c == nil || c.Modifier != "approxAnswers" || c.Phase != "shown" {
		return
	}
	if _, ok := g.byID[id]; !ok {
		return
	}
	g.approx[id] = true
	g.clearTimer()
	c.Phase = "answer"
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
	g.runTimer(g.answerMs)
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
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	AnswerSubmitted bool    `json:"answerSubmitted"`
	Answer          *string `json:"answer,omitempty"`
	Result          *string `json:"result,omitempty"`
}
type OutCurrent struct {
	R           int           `json:"r"`
	Th          int           `json:"th"`
	Q           int           `json:"q"`
	Theme       string        `json:"theme"`
	Price       int           `json:"price"`
	Text        string        `json:"text,omitempty"`
	Image       string        `json:"image,omitempty"`
	Audio       string        `json:"audio,omitempty"`
	Video       string        `json:"video,omitempty"`
	Phase       string        `json:"phase"`
	BuzzOpen    bool          `json:"buzzOpen"`
	BuzzedBy    *OutBuzzedBy  `json:"buzzedBy"`
	Answer      string        `json:"answer,omitempty"`
	AnswerImage string        `json:"answerImage,omitempty"`
	AnswerAudio string        `json:"answerAudio,omitempty"`
	AnswerVideo string        `json:"answerVideo,omitempty"`
	Timer       *OutTimer     `json:"timer"`
	Modifier    string        `json:"modifier,omitempty"`
	Stake       int           `json:"stake,omitempty"`
	Answerers   []OutAnswerer `json:"answerers,omitempty"`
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
	Phase       string           `json:"phase"`
	Themes      []OutFinalTheme  `json:"themes"`
	ActiveTheme *string          `json:"activeTheme"`
	Text        string           `json:"text,omitempty"`
	Image       string           `json:"image,omitempty"`
	Answer      string           `json:"answer,omitempty"`
	Players     []OutFinalPlayer `json:"players"`
	MyMaxWager  *int             `json:"myMaxWager"`
	MyWager     *int             `json:"myWager"`
}
type OutState struct {
	PackName   string      `json:"packName"`
	RoundIndex int         `json:"roundIndex"`
	RoundName  string      `json:"roundName"`
	Rounds     []OutRound  `json:"rounds"`
	Board      []OutTheme  `json:"board"`
	Players    []OutPlayer `json:"players"`
	Current    *OutCurrent `json:"current"`
	Final      *OutFinal   `json:"final"`
}

func strPtr(s string) *string { return &s }
func intPtr(i int) *int       { return &i }

func (g *Game) buildState(isHost bool, viewerID string) OutState {
	var roundName string
	if g.roundIndex < len(g.pack.Rounds) {
		roundName = g.pack.Rounds[g.roundIndex].Name
	}
	rounds := make([]OutRound, len(g.pack.Rounds))
	for i, r := range g.pack.Rounds {
		rounds[i] = OutRound{Name: r.Name, Final: r.Final}
	}
	players := make([]OutPlayer, 0, len(g.players))
	for _, p := range g.players {
		locked := false
		if g.current != nil {
			locked = g.current.Locked[p.ID]
		}
		players = append(players, OutPlayer{
			ID: p.ID, Name: p.Name, Score: p.Score, Connected: p.Connected,
			Locked: locked, Approx: g.approx[p.ID],
		})
	}

	st := OutState{
		PackName: g.pack.Name, RoundIndex: g.roundIndex, RoundName: roundName,
		Rounds: rounds, Players: players, Board: []OutTheme{},
	}
	if g.final != nil {
		f := g.buildFinal(isHost, viewerID)
		st.Final = &f
	} else {
		st.Board = g.buildBoard()
		st.Current = g.buildCurrent(isHost)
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

func (g *Game) buildCurrent(isHost bool) *OutCurrent {
	c := g.current
	if c == nil {
		return nil
	}
	question := g.getQuestion(c.R, c.Th, c.Q)
	revealed := c.Phase == "answer"
	showAnswer := isHost || revealed

	oc := &OutCurrent{
		R: c.R, Th: c.Th, Q: c.Q,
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
		oc.Answer = question.Answer
		oc.AnswerImage = question.AnswerImage
		oc.AnswerAudio = question.AnswerAudio
		oc.AnswerVideo = question.AnswerVideo
	}
	if c.TimerEndsAt != 0 {
		r := c.TimerEndsAt - nowMs()
		if r < 0 {
			r = 0
		}
		oc.Timer = &OutTimer{Running: true, RemainingMs: r}
	} else if c.TimerRemainingMs >= 0 && c.Phase != "answer" {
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
			if showAll {
				if a, ok := c.Answers[p.ID]; ok {
					e.Answer = strPtr(a)
				}
				if r, ok := c.Results[p.ID]; ok {
					e.Result = strPtr(r)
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
		if isHost || done {
			out.Answer = activeQuestion.Answer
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
	A        string `json:"a"`
	R        int    `json:"r"`
	Th       int    `json:"th"`
	Q        int    `json:"q"`
	Index    int    `json:"index"`
	PlayerID string `json:"playerId"`
	Delta    int    `json:"delta"`
	Value    int    `json:"value"`
	Amount   int    `json:"amount"`
	Correct  bool   `json:"correct"`
}

type inMsg struct {
	T        string          `json:"t"`
	HostKey  string          `json:"hostKey"`
	Name     string          `json:"name"`
	PlayerID string          `json:"playerId"`
	Amount   int             `json:"amount"`
	Text     string          `json:"text"`
	Action   json.RawMessage `json:"action"`
}

func (g *Game) handle(c *Conn, raw []byte) {
	var m inMsg
	if json.Unmarshal(raw, &m) != nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()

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
		g.send(c, map[string]interface{}{"t": "welcome", "you": map[string]string{"id": "host", "role": "host", "name": "Ведущий"}})
		g.broadcast()

	case "joinScreen":
		if m.HostKey != g.hostKey {
			g.send(c, map[string]interface{}{"t": "error", "message": "Неверный ключ ведущего"})
			return
		}
		c.role = "screen"
		g.send(c, map[string]interface{}{"t": "welcome", "you": map[string]string{"id": "screen", "role": "screen", "name": "Экран"}})
		g.sendState(c)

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

	case "roundAnswer":
		if c.role != "player" || c.playerID == "" {
			return
		}
		if g.roundAnswer(c.playerID, m.Text) {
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
		switch a.A {
		case "pick":
			g.pick(a.R, a.Th, a.Q)
		case "openBuzzer":
			g.openBuzzer()
		case "accept":
			g.accept()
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
		case "kick":
			g.kick(a.PlayerID)
		case "assignQuestion":
			g.assignQuestion(a.PlayerID)
		case "openAllPlay":
			g.openAllPlay()
		case "startAllJudging":
			g.startAllJudging()
		case "judgeAllPlay":
			g.judgeAllPlay(a.PlayerID, a.Correct)
		case "flipScore":
			g.flipScore(a.PlayerID)
		case "grantPoints":
			g.grantPoints(a.PlayerID, a.Amount)
		case "setApprox":
			g.setApprox(a.PlayerID)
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
				p.Connected = false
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
	firstOf := func(items []siqpack.Item, kind string) string {
		for _, it := range items {
			if it.Kind == kind && it.Ref != "" {
				return reg(it.Ref)
			}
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
	for _, r := range pkg.Rounds {
		or := PackRound{Name: r.Name, Final: r.Final}
		for _, t := range r.Themes {
			ot := PackTheme{Name: t.Name}
			for _, q := range t.Questions {
				pq := PackQuestion{
					Price:       q.Price,
					Text:        joinText(q.Question),
					Image:       firstOf(q.Question, "image"),
					Audio:       firstOf(q.Question, "audio"),
					Video:       firstOf(q.Question, "video"),
					AnswerImage: firstOf(q.Answer, "image"),
					AnswerAudio: firstOf(q.Answer, "audio"),
					AnswerVideo: firstOf(q.Answer, "video"),
					Modifier:    mapModifier(q.Type),
				}
				ans := strings.Join(q.Right, " / ")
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

// findPack locates the .siq to play: the PACK env var, else "pack.siq", else
// the single .siq next to the executable or in the working directory.
func findPack() (string, error) {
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
	log.Printf("Пак: %q — раундов %d, вопросов %d, медиа %d (%s)",
		pack.Name, len(pack.Rounds), countQuestions(pack), len(media), filepath.Base(packPath))
	game := NewGame(pack, int64(buzzSeconds)*1000, int64(answerSeconds)*1000, hostKey)

	// Встроенный фронт
	sub, err := fs.Sub(distFS, "client/dist")
	if err != nil {
		log.Fatal(err)
	}
	fileServer := http.FileServer(http.FS(sub))

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", game.handleWS)
	// Медиа берётся прямо из .siq (в памяти под ASCII-именами m0001.jpg…).
	mux.HandleFunc("/media/", func(w http.ResponseWriter, r *http.Request) {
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
		w.Write(b)
	})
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
