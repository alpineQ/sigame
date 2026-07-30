package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// customQ is a hand-written question injected into a target theme (not pulled
// from any source pack) — used for the final and for filling short themes.
// If image is set, it's a picture question loaded from disk (relative to the
// rebuild -media dir); otherwise question holds the text.
type customQ struct {
	question string // question text shown to players
	image    string // disk image filename (picture question); overrides question
	answer   string // reveal text shown after (optional)
	right    string // correct answer
	qtype    string // optional question type attribute
}

// planTheme is one target theme: its questions come from one or more source
// themes (matched by trimmed name), merged in order and trimmed to `take`.
// If custom is set, those questions are appended after the source ones.
type planTheme struct {
	name    string
	sources []string
	take    int
	custom  []customQ
}

type planRound struct {
	name   string
	rtype  string
	prices []int // price ladder, applied position-by-position within each theme
	themes []planTheme
}

// rebuildPlan is the target structure for "Отобранный пак": 3 rounds × 5 themes,
// each theme normalized to 5 questions with a per-round price ladder. The final
// round is intentionally left out — the user adds it separately.
//
// Source theme names are matched trimmed (the export left stray spaces/emoji).
func rebuildPlan() []planRound {
	return []planRound{
		{
			name:   "Раунд 1. Разминка",
			prices: []int{100, 200, 300, 400, 500},
			themes: []planTheme{
				{name: "Фильмы", sources: []string{"Фильмы"}, take: 5},
				{name: "ТВ-шоу", sources: []string{"ТВ-шоу"}, take: 5},
				{name: "Рандомные цитаты", sources: []string{"Рандомные цитаты"}, take: 5},
				{name: "РЕКЛАМА", sources: []string{"РЕКЛАМА"}, take: 5},
				{name: "Знаменитости по части тела", sources: []string{"Знаменитости по части тела"}, take: 5},
			},
		},
		{
			name:   "Раунд 2. Разгон",
			prices: []int{200, 400, 600, 800, 1000},
			themes: []planTheme{
				{name: "Фастфуд", sources: []string{"Фастфуд"}, take: 5},
				{name: "Рекорды из книги Гиннесса", sources: []string{"Рекорды из книги Гинесса (Угадать рекорд по фото)"}, take: 5},
				{name: "Нахрена оно нужно? (Товары с Алика)", sources: []string{"Нахрена оно нужно? (Товары с Алика)"}, take: 5},
				{name: "📺 Телепедерачи", sources: []string{"📺 Телепедерачи"}, take: 5},
				{name: "🔤 -НЕВ-", sources: []string{"🔤 -НЕВ-"}, take: 5},
			},
		},
		{
			name:   "Раунд 3. Добивка",
			prices: []int{300, 600, 900, 1200, 1500},
			themes: []planTheme{
				{name: "🧱🐟 Нейроблокунь", sources: []string{"🧱🐟 Нейроблокунь"}, take: 5},
				{name: "Что было дальше?", sources: []string{"Продолжите фразу", "Локальные мемесы"}, take: 5},
				{name: "Краткий пересказ фильмов", sources: []string{"Краткий пересказ фильмов"}, take: 5},
				{name: "Краткий пересказ книги", sources: []string{"Краткий пересказ книги"}, take: 5},
				{name: "Ребусы (страны)", sources: []string{"Ребусы (страны)"}, take: 5, custom: []customQ{{
					image:  "судан.jpg",
					answer: "суд + Ан(-24) = Судан",
					right:  "Судан",
				}}},
			},
		},
		{
			name:   "Финал",
			rtype:  "final",
			prices: []int{0},
			themes: []planTheme{
				{name: "Богатство и слава", take: 1, custom: []customQ{{
					question: "Джоан Роулинг стала первой, кому из-за деятельности определённого рода пришлось покинуть ЕГО.",
					answer:   "Список миллиардеров «Форбс». Роулинг пожертвовала на благотворительность более 160 миллионов долларов и в результате в 2012 году, по оценкам «Форбс», перестала быть миллиардером. Ранее никто не покидал список миллиардеров «Форбс» по такой причине.",
					right:    "Список миллиардеров «Форбс»",
				}}},
			},
		},
	}
}

var xmlTextReplacer = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func xmlText(s string) string { return xmlTextReplacer.Replace(s) }

// synthQuestion builds a Question from hand-written text (v5 content model),
// with no media references.
func synthQuestion(c customQ) Question {
	var inner strings.Builder
	inner.WriteString(`<params><param name="question" type="content"><item>`)
	inner.WriteString(xmlText(c.question))
	inner.WriteString(`</item></param>`)
	if c.answer != "" {
		inner.WriteString(`<param name="answer" type="content"><item>`)
		inner.WriteString(xmlText(c.answer))
		inner.WriteString(`</item></param>`)
	}
	inner.WriteString(`</params>`)
	if c.right != "" {
		inner.WriteString(`<right><answer>` + xmlText(c.right) + `</answer></right>`)
	}
	return Question{inner: inner.String(), rawType: c.qtype}
}

// synthImageQuestion builds a picture question from a disk image, returning the
// Question plus the image bytes keyed by its in-pack logical path.
func synthImageQuestion(c customQ, mediaDir string) (Question, map[string][]byte, error) {
	data, err := os.ReadFile(filepath.Join(mediaDir, c.image))
	if err != nil {
		return Question{}, nil, err
	}
	name := filepath.Base(c.image)
	logical := "Images/" + name
	var inner strings.Builder
	inner.WriteString(`<params><param name="question" type="content"><item type="image" isRef="True">`)
	inner.WriteString(xmlText(name))
	inner.WriteString(`</item></param>`)
	if c.answer != "" {
		inner.WriteString(`<param name="answer" type="content"><item>` + xmlText(c.answer) + `</item></param>`)
	}
	inner.WriteString(`</params>`)
	if c.right != "" {
		inner.WriteString(`<right><answer>` + xmlText(c.right) + `</answer></right>`)
	}
	q := Question{inner: inner.String(), rawType: c.qtype, logicals: []string{logical}}
	return q, map[string][]byte{logical: data}, nil
}

// qItem is a question plus any disk-loaded media it references.
type qItem struct {
	q   Question
	ext map[string][]byte
}

// buildRebuild restructures a source pack according to rebuildPlan(). Custom
// image questions load their pictures from mediaDir.
func buildRebuild(src *Pack, packName, mediaDir string) (*exportResult, error) {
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
	for _, pr := range rebuildPlan() {
		or := outRd{name: pr.name, rtype: pr.rtype}
		for _, pt := range pr.themes {
			var items []qItem
			var missingSrc []string
			for _, s := range pt.sources {
				key := strings.TrimSpace(s)
				if got, ok := idx[key]; ok {
					for _, q := range got {
						items = append(items, qItem{q: q})
					}
				} else {
					missingSrc = append(missingSrc, s)
				}
			}
			if len(missingSrc) > 0 {
				warnings = append(warnings, fmt.Sprintf("тема %q: не найдены исходные темы: %s", pt.name, strings.Join(missingSrc, ", ")))
			}
			for _, c := range pt.custom {
				if c.image != "" {
					q, ext, err := synthImageQuestion(c, mediaDir)
					if err != nil {
						warnings = append(warnings, fmt.Sprintf("тема %q: не удалось загрузить картинку %q: %v", pt.name, c.image, err))
						continue
					}
					items = append(items, qItem{q: q, ext: ext})
				} else {
					items = append(items, qItem{q: synthQuestion(c)})
				}
			}
			if len(items) > pt.take {
				items = items[:pt.take] // trim overlong themes (keep first N)
			}
			if len(items) < pt.take {
				warnings = append(warnings, fmt.Sprintf("тема %q: вопросов %d из %d — дописать ещё %d", pt.name, len(items), pt.take, pt.take-len(items)))
			}
			ot := outTh{name: pt.name}
			for i, it := range items {
				price := pr.prices[len(pr.prices)-1]
				if i < len(pr.prices) {
					price = pr.prices[i]
				}
				ot.qs = append(ot.qs, outQ{pk: src, q: it.q, priceStr: strconv.Itoa(price), ext: it.ext})
			}
			or.qsThemes = append(or.qsThemes, ot)
		}
		rounds = append(rounds, or)
	}

	res, err := assembleSIQ(packName, rounds)
	if err != nil {
		return nil, err
	}
	res.Warnings = append(res.Warnings, warnings...)
	return res, nil
}
