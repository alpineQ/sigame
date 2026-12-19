package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// customQ is a hand-written question injected into a target theme (not pulled
// from any source pack) — used for the final and for filling short themes.
// The media fields name files under the rebuild -media dir; they are bundled
// into the pack alongside the text, so a question can play a track while its
// answer shows the clip it came from.
type customQ struct {
	question    string // question text shown to players
	image       string // disk image filename shown with the question
	audio       string // disk audio filename played with the question
	answer      string // reveal text shown after (optional)
	answerVideo string // disk video filename played on the reveal
	right       string // correct answer
	qtype       string // optional question type attribute
}

// planTheme is one target theme: its questions come from one or more source
// themes (matched by trimmed name), merged in order and trimmed to `take`.
// Indices listed in drop are removed from the merged list first, so a theme can
// shed a specific weak or duplicated question rather than just its tail.
// If custom is set, those questions are appended after the source ones.
type planTheme struct {
	name    string
	sources []string
	take    int
	drop    []int // 0-based positions in the merged source list to skip
	ranks   []int // tie map over the final question list; see themePrices
	custom  []customQ
}

// flatRanks ties every question in a theme together: the source pack left them
// all at one price because the theme has no difficulty gradient (a yes/no
// theme, a guessing theme), and that has to survive normalization.
func flatRanks(n int) []int { return make([]int, n) }

// themePrices lays the round's ladder over a theme's questions. Questions
// sharing a rank are tied and split the average of the ladder slots they
// occupy together, so the theme's point pool is unchanged and equal-priced
// questions stay equal. Empty ranks means every question is distinct and walks
// the ladder straight.
func themePrices(ladder []int, n int, ranks []int) []int {
	slot := make([]int, n)
	for i := range slot {
		switch {
		case i < len(ladder):
			slot[i] = ladder[i]
		case len(ladder) > 0:
			slot[i] = ladder[len(ladder)-1]
		}
	}
	if len(ranks) != n {
		return slot
	}
	sum, cnt := map[int]int{}, map[int]int{}
	for i, r := range ranks {
		sum[r] += slot[i]
		cnt[r]++
	}
	out := make([]int, n)
	for i, r := range ranks {
		// Round to 50 so averaged ties stay board-friendly numbers.
		out[i] = int(math.Round(float64(sum[r])/float64(cnt[r])/50)) * 50
	}
	return out
}

type planRound struct {
	name   string
	rtype  string
	prices []int // price ladder, applied position-by-position within each theme
	themes []planTheme
}

// planPack is one output .siq built from the shared source pack.
type planPack struct {
	file   string // output filename
	name   string // package name written into content.xml
	rounds []planRound
}

// rebuildPlans splits "Отобранный пак" into three files: two playable games of
// 3 rounds × 5 themes each, plus a stash of the leftovers.
//
// Rounds are grouped by the NATIVE question count of their themes, so almost
// nothing gets cut: the pack happens to hold exactly five 6-question themes,
// six 7-question ones and seventeen 8-question ones. Only the two odd sizes
// ("Зови Деда" 9, "8 BIT" 10) force a mixed round, handled in game 1 round 3 by
// levelling everyone up to 9 rather than cutting down to 8.
//
// Source theme names are matched trimmed (the export left stray spaces).
func rebuildPlans() []planPack {
	return []planPack{
		{
			file: "Игра-1.siq",
			name: "Игра 1",
			rounds: []planRound{
				{
					name:   "Раунд 1",
					prices: []int{100, 200, 300, 400, 500, 600},
					themes: []planTheme{
						{name: "ФРИКИ", sources: []string{"ФРИКИ"}, take: 6},
						{name: "20!8", sources: []string{"20!8"}, take: 6},
						// Source prices were 1,1,2,3,3,4: Гейтс/Эминем and Такер/Пачино
						// were rated equal, so they stay equal here too.
						{name: "Famous Mugshots", sources: []string{"Famous People Mugshots"}, take: 6, ranks: []int{1, 1, 2, 3, 3, 4}},
						{name: "Спорт", sources: []string{"Спорт"}, take: 6},
						{name: "Литература", sources: []string{"Литература"}, take: 6},
					},
				},
				{
					name:   "Раунд 2",
					prices: []int{200, 400, 600, 800, 1000, 1200, 1400, 1600},
					themes: []planTheme{
						{name: "Советское аниме", sources: []string{"Советский фильм по аниме адаптации"}, take: 8},
						// "Бальзам звёздочка" убран, чтобы тема встала в раунд по 8.
						{name: "Зови Деда", sources: []string{"Зови Деда"}, drop: []int{3}, take: 8},
						{name: "Знаменитости в детстве", sources: []string{"Знаменитости в детстве"}, take: 8},
						// Flat in the source (600 × 8 / 500 × 8): the author saw no
						// difficulty gradient here, so the ladder must not invent one.
						{name: "Собаки сутулые", sources: []string{"Собаки сутулые"}, take: 8, ranks: flatRanks(8)},
						{name: "Знак зодиака по описанию", sources: []string{"Знак зодиака по описанию"}, take: 8, ranks: flatRanks(8)},
					},
				},
				{
					name:   "Раунд 3",
					prices: []int{300, 600, 900, 1200, 1500, 1800, 2100, 2400, 2700},
					themes: []planTheme{
						// Тема на вопрос короче раунда: девятую клетку движок добьёт
						// бонусом, так что дорисовывать девятое фото не нужно.
						{name: "...такой молодой и юный...", sources: []string{"...такой молодой и юный..."}, take: 8},
						// "Гравити фолз" is the one instrumental TV intro among nine
						// "artist — track" questions: no performer to name, so it goes.
						{name: "8 BIT", sources: []string{"8 BIT"}, drop: []int{2}, take: 9},
						{name: "Фильм по одному предложению", sources: []string{"Фильм по одному предложению"}, take: 9, custom: []customQ{
							{
								question: "Страдающий бессонницей мужчина заводит друга и организует кружок по интересам.",
								right:    "Бойцовский клуб",
							},
							{
								question: "Заключённый два десятилетия увлекается геологией и коллекционирует постеры с актрисами.",
								right:    "Побег из Шоушенка",
							},
						}},
						{name: "«Что это за покемон?»", sources: []string{`"Что это за покемон?"`}, take: 9, ranks: flatRanks(9), custom: []customQ{{
							question: "Газлайтинг",
							right:    "Форма психологического насилия, при которой человека методично заставляют сомневаться в собственной памяти и адекватности восприятия",
						}}},
						{name: "Эх, шарик, я как и ты был на цепи", sources: []string{"Эх, шарик, я как и ты был на цепи"}, take: 9, custom: []customQ{{
							question: "Грев",
							answer:   "Передача с воли: продукты, чай, сигареты. «Грев» — то, чем поддерживают тех, кто сидит.",
							right:    "Передача с воли (еда, чай, сигареты)",
						}}},
					},
				},
				{
					name:   "Финал",
					rtype:  "final",
					prices: []int{0},
					themes: []planTheme{
						{name: "Видеоигры", take: 1, custom: []customQ{{
							question: "Усы, кепка и комбинезон появились у Марио не по замыслу художника, а вынужденно — все три детали решали одну и ту же проблему. Какую?",
							answer:   "Ограничения 8-битной графики. В спрайте 16×16 пикселей не получалось нарисовать рот — его заменили усами; не получалось нарисовать волосы — надели кепку; движение рук на однотонном теле не читалось — сделали комбинезон с контрастными рукавами.",
							right:    "Ограничения 8-битной графики: слишком мало пикселей, чтобы нарисовать рот, волосы и различимые руки",
						}}},
					},
				},
			},
		},
		{
			file: "Игра-2.siq",
			name: "Игра 2",
			rounds: []planRound{
				{
					name:   "Раунд 1",
					prices: []int{100, 200, 300, 400, 500, 600, 700},
					themes: []planTheme{
						{name: "Смена пола", sources: []string{"Смена пола"}, take: 7},
						{name: "Мультфильм по эмодзи", sources: []string{"Мультфильм по эмодзи"}, take: 7},
						{name: "Мульт по хуманизации персонажей", sources: []string{"Мульт по хуманизации персонажей"}, take: 7},
						{name: "Из какого фильма трек", sources: []string{"Из какого фильма трек"}, take: 7},
						{name: "Биология", sources: []string{"Биология"}, take: 7},
					},
				},
				{
					name:   "Раунд 2",
					prices: []int{200, 400, 600, 800, 1000, 1200, 1400, 1600},
					themes: []planTheme{
						// Both flat in the source (750 × 8 and 600 × 8).
						{name: "Торт или нет?", sources: []string{"Торт или нет?"}, take: 8, ranks: flatRanks(8)},
						{name: "Значение какой поговорки?", sources: []string{"Значение какой поговорки?"}, take: 8, ranks: flatRanks(8)},
						{name: "Музыканты по визуализации песен", sources: []string{"Музыканты по визуализции песен"}, take: 8},
						{name: "3 фильма по актёру", sources: []string{"3 фильма по актёру"}, take: 8},
						{name: "Их было четверо, четыре пацана...", sources: []string{"Их было четверо, четыре пацана..."}, take: 8},
					},
				},
				{
					name:   "Раунд 3",
					prices: []int{300, 600, 900, 1200, 1500, 1800, 2100, 2400},
					themes: []planTheme{
						{name: "Нейросеть рисует фильм", sources: []string{"Нейросеть рисует фильм"}, take: 8},
						{name: "Карты, карты, карты!", sources: []string{"Карты, карты, карты!"}, take: 8},
						{name: "Literally me", sources: []string{"Literally me"}, take: 8},
						{name: "Сериал по Лего", sources: []string{"Сериал по Лего"}, take: 8},
						{name: "Мульт по одному предложению", sources: []string{"Мульт по одному предложению"}, take: 8, ranks: flatRanks(8)},
					},
				},
				{
					name:   "Финал",
					rtype:  "final",
					prices: []int{0},
					themes: []planTheme{
						{name: "Интернет", take: 1, custom: []customQ{{
							question: "В 2014 году YouTube пришлось срочно переписать счётчик просмотров с 32-битного на 64-битный: прежнего максимума в 2 147 483 647 не хватило. Какое видео его переполнило?",
							answer:   "«Gangnam Style» группы PSY — первое видео, перешагнувшее и миллиард просмотров, и предел 32-битного счётчика.",
							right:    "Gangnam Style",
						}}},
					},
				},
			},
		},
		{
			file: "Копилка.siq",
			name: "Копилка",
			rounds: []planRound{
				{
					name:   "Заготовка",
					prices: []int{100, 200, 300, 400, 500, 600},
					themes: []planTheme{
						{name: "Математика", sources: []string{"Математика"}, take: 6, custom: []customQ{{
							question: "Как называется число, равное десяти в сотой степени?",
							answer:   "Гугол — единица со ста нулями. От него произошло название Google: основатели ошиблись в написании при регистрации домена.",
							right:    "Гугол",
						}}},
						{name: "Разное", sources: []string{"Разное"}, take: 4},
						// Written for "Значение какой поговорки?" back when that theme
						// sat in a 9-question round; it kept its 8, so this waits here.
						{name: "Поговорки (запас)", take: 1, custom: []customQ{{
							question: "Итог дела оценивают только после его завершения, а не заранее.",
							right:    "Цыплят по осени считают",
						}}},
						// Угадайка на слух: играет 30-секундный отрезок, на показе
						// ответа крутится сам ролик. Сложность у всех вопросов одна —
						// отсюда flatRanks, иначе лесенка выдумает несуществующий
						// градиент. Дистракторы держат один признак от правильного
						// варианта и ломают другой, чтобы догадаться можно было
						// только по характеру музыки, а не по нелепости формулировки.
						{name: "Музыка, под которую удобно…", take: 7, ranks: flatRanks(7), custom: []customQ{
							{
								question:    "Что за ролик звучит?\n\n1. Помидор крутится под военный марш XIX века\n2. Помидор крутится под аристократическую музыку XVIII века\n3. Огурец крутится под аристократическую музыку XVIII века\n4. Помидор медленно вращается под церковный хорал",
								audio:       "udobno-pomidor.mp3",
								answer:      "«помидор крутится под аристократическую музыку 18-го века»",
								answerVideo: "udobno-pomidor.mp4",
								right:       "2 — помидор крутится под аристократическую музыку 18-го века",
							},
							{
								question:    "Что за ролик звучит?\n\n1. Банан крутится под шансон из маршрутки\n2. Ананас крутится под молодёжный трек XXI века\n3. Банан пляшет под народную плясовую\n4. Банан крутится под молодёжный трек XXI века",
								audio:       "udobno-banan.mp3",
								answer:      "«банан крутится под молодёжный трек 21-го века»",
								answerVideo: "udobno-banan.mp4",
								right:       "4 — банан крутится под молодёжный трек 21-го века",
							},
							{
								question:    "Что за ролик звучит?\n\n1. Музыка, под которую удобно думать, что ты атомная бомба\n2. Музыка, под которую удобно думать, что ты падающий спутник\n3. Музыка, под которую удобно думать, что ты последний рыцарь на поле боя\n4. Музыка, под которую удобно идти против ветра в замедленной съёмке",
								audio:       "udobno-bomba.mp3",
								answer:      "«музыка под которую удобно думать что ты атомная бомба»",
								answerVideo: "udobno-bomba.mp4",
								right:       "1 — музыка, под которую удобно думать, что ты атомная бомба",
							},
							{
								question:    "Что за ролик звучит?\n\n1. Трагическая музыка, под которую удобно думать, что ты остывший чай\n2. Трагическая музыка, под которую удобно думать, что ты последний лист на дереве\n3. Трагическая музыка, под которую удобно думать, что ты линолеум\n4. Трагическая музыка, под которую удобно думать, что ты забытый в поле трактор",
								audio:       "udobno-linoleum.mp3",
								answer:      "«трагическая музыка под которую удобно думать что ты линолеум»",
								answerVideo: "udobno-linoleum.mp4",
								right:       "3 — трагическая музыка, под которую удобно думать, что ты линолеум",
							},
							{
								question:    "Что за ролик звучит?\n\n1. Грустная тыква стоит, но вдруг приходит весёлый горох\n2. Весёлая тыква стоит, но вдруг приходит грустный горох\n3. Весёлый горох стоит, но вдруг приходит грустная тыква\n4. Весёлая свёкла идёт, но вдруг встречает злой кабачок",
								audio:       "udobno-tykva.mp3",
								answer:      "«Веселая тыква стоит, но вдруг приходит грустный горох»",
								answerVideo: "udobno-tykva.mp4",
								right:       "2 — весёлая тыква стоит, но вдруг приходит грустный горох",
							},
							{
								question:    "Что за ролик звучит?\n\n1. Позитивная музыка, под которую удобно думать, что ты посудомоечная машина\n2. Позитивная музыка, под которую удобно думать, что ты пылесос\n3. Позитивная музыка, под которую удобно думать, что ты микроволновка на последних секундах\n4. Позитивная музыка, под которую удобно думать, что ты стиральная машина",
								audio:       "udobno-stiralka.mp3",
								answer:      "«позитивная музыка под которую удобно думать что ты стиральная машина»",
								answerVideo: "udobno-stiralka.mp4",
								right:       "4 — позитивная музыка, под которую удобно думать, что ты стиральная машина",
							},
							{
								question:    "Что за ролик звучит?\n\n1. Музыка, под которую удобно думать, что ты холодильник в студенческой общаге\n2. Музыка, под которую удобно думать, что ты омский холодильник\n3. Музыка, под которую удобно думать, что ты иркутский холодильник\n4. Музыка, под которую удобно думать, что ты иркутский трамвай",
								audio:       "udobno-holodilnik.mp3",
								answer:      "«музыка под которую удобно думать что ты Иркутский холодильник»",
								answerVideo: "udobno-holodilnik.mp4",
								right:       "3 — музыка, под которую удобно думать, что ты Иркутский холодильник",
							},
						}},
					},
				},
			},
		},
	}
}

// stripQuestionType вычищает тип вопроса из .siq: аукционы, коты и прочие
// модификаторы движок раздаёт сам, заново на каждую партию, поэтому собранный
// пак должен быть нейтральным. Иначе один и тот же вопрос всегда был бы
// аукционом, а часть модификаторов утекала бы в неигровые файлы.
func stripQuestionType(q Question) Question {
	q.rawType = ""
	for {
		i := strings.Index(q.inner, "<type")
		if i < 0 {
			return q
		}
		if n := strings.Index(q.inner[i:], "</type>"); n >= 0 {
			q.inner = q.inner[:i] + q.inner[i+n+len("</type>"):]
			continue
		}
		if n := strings.Index(q.inner[i:], "/>"); n >= 0 {
			q.inner = q.inner[:i] + q.inner[i+n+2:]
			continue
		}
		return q
	}
}

var xmlTextReplacer = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func xmlText(s string) string { return xmlTextReplacer.Replace(s) }

// synthQuestion builds a Question from a hand-written customQ (v5 content
// model), returning it alongside any disk media it pulled in, keyed by the
// logical path the file takes inside the pack. Media comes first in each
// param so the player hears or sees it above the accompanying text.
func synthQuestion(c customQ, mediaDir string) (Question, map[string][]byte, error) {
	ext := map[string][]byte{}
	var logicals []string

	// ref loads a disk file into the pack and returns the <item> that points at
	// it. The in-pack folder is the one siqpack resolves that kind against.
	ref := func(kind, folder, file string) (string, error) {
		data, err := os.ReadFile(filepath.Join(mediaDir, file))
		if err != nil {
			return "", err
		}
		name := filepath.Base(file)
		logical := folder + "/" + name
		ext[logical] = data
		logicals = append(logicals, logical)
		return `<item type="` + kind + `" isRef="True">` + xmlText(name) + `</item>`, nil
	}

	var question, answer strings.Builder
	for _, m := range []struct {
		file, kind, folder string
		into               *strings.Builder
	}{
		{c.image, "image", "Images", &question},
		{c.audio, "audio", "Audio", &question},
		{c.answerVideo, "video", "Video", &answer},
	} {
		if m.file == "" {
			continue
		}
		item, err := ref(m.kind, m.folder, m.file)
		if err != nil {
			return Question{}, nil, err
		}
		m.into.WriteString(item)
	}
	if c.question != "" {
		question.WriteString(`<item>` + xmlText(c.question) + `</item>`)
	}
	if c.answer != "" {
		answer.WriteString(`<item>` + xmlText(c.answer) + `</item>`)
	}

	var inner strings.Builder
	inner.WriteString(`<params><param name="question" type="content">`)
	inner.WriteString(question.String())
	inner.WriteString(`</param>`)
	if answer.Len() > 0 {
		inner.WriteString(`<param name="answer" type="content">` + answer.String() + `</param>`)
	}
	inner.WriteString(`</params>`)
	if c.right != "" {
		inner.WriteString(`<right><answer>` + xmlText(c.right) + `</answer></right>`)
	}
	q := Question{inner: inner.String(), rawType: c.qtype, logicals: logicals}
	return q, ext, nil
}

// qItem is a question plus any disk-loaded media it references.
type qItem struct {
	q   Question
	ext map[string][]byte
}

// buildRebuild restructures a source pack according to one planPack. Custom
// image questions load their pictures from mediaDir.
func buildRebuild(src *Pack, pp planPack, mediaDir string) (*exportResult, error) {
	// Index every source question by its trimmed theme name.
	idx := map[string][]Question{}
	for _, r := range src.Rounds {
		for _, t := range r.Themes {
			key := strings.TrimSpace(t.Name)
			idx[key] = append(idx[key], t.Questions...)
		}
	}

	var rounds []outRd
	var warnings []string
	for _, pr := range pp.rounds {
		or := outRd{name: pr.name, rtype: pr.rtype}
		for _, pt := range pr.themes {
			var items []qItem
			var missingSrc []string
			for _, s := range pt.sources {
				key := strings.TrimSpace(s)
				if got, ok := idx[key]; ok {
					for _, q := range got {
						items = append(items, qItem{q: stripQuestionType(q)})
					}
				} else {
					missingSrc = append(missingSrc, s)
				}
			}
			if len(missingSrc) > 0 {
				warnings = append(warnings, fmt.Sprintf("тема %q: не найдены исходные темы: %s", pt.name, strings.Join(missingSrc, ", ")))
			}
			if len(pt.drop) > 0 {
				skip := map[int]bool{}
				for _, i := range pt.drop {
					if i < 0 || i >= len(items) {
						warnings = append(warnings, fmt.Sprintf("тема %q: нечего выбрасывать на позиции %d (вопросов %d)", pt.name, i, len(items)))
						continue
					}
					skip[i] = true
				}
				kept := items[:0:0]
				for i, it := range items {
					if !skip[i] {
						kept = append(kept, it)
					}
				}
				items = kept
			}
			for _, c := range pt.custom {
				q, ext, err := synthQuestion(c, mediaDir)
				if err != nil {
					warnings = append(warnings, fmt.Sprintf("тема %q: не удалось загрузить медиа: %v", pt.name, err))
					continue
				}
				items = append(items, qItem{q: q, ext: ext})
			}
			if len(items) > pt.take {
				items = items[:pt.take] // trim overlong themes (keep first N)
			}
			if len(items) < pt.take {
				warnings = append(warnings, fmt.Sprintf("тема %q: вопросов %d из %d — дописать ещё %d", pt.name, len(items), pt.take, pt.take-len(items)))
			}
			if len(pt.ranks) > 0 && len(pt.ranks) != len(items) {
				warnings = append(warnings, fmt.Sprintf("тема %q: связок цен %d, а вопросов %d — лесенка роздана без них", pt.name, len(pt.ranks), len(items)))
			}
			ot := outTh{name: pt.name}
			prices := themePrices(pr.prices, len(items), pt.ranks)
			for i, it := range items {
				ot.qs = append(ot.qs, outQ{pk: src, q: it.q, priceStr: strconv.Itoa(prices[i]), ext: it.ext})
			}
			or.qsThemes = append(or.qsThemes, ot)
		}
		rounds = append(rounds, or)
	}

	res, err := assembleSIQ(pp.name, rounds)
	if err != nil {
		return nil, err
	}
	res.Warnings = append(res.Warnings, warnings...)
	return res, nil
}
