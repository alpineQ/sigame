package main

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
)

// ---- SIQ v5 XML model (only what we need) --------------------------------

type xmlPackage struct {
	XMLName     xml.Name   `xml:"package"`
	Name        string     `xml:"name,attr"`
	Version     string     `xml:"version,attr"`
	Restriction string     `xml:"restriction,attr"`
	Date        string     `xml:"date,attr"`
	Difficulty  string     `xml:"difficulty,attr"`
	Logo        string     `xml:"logo,attr"`
	Language    string     `xml:"language,attr"`
	Tags        []string   `xml:"tags>tag"`
	Rounds      []xmlRound `xml:"rounds>round"`
}

type xmlRound struct {
	Name   string     `xml:"name,attr"`
	Type   string     `xml:"type,attr"`
	Themes []xmlTheme `xml:"themes>theme"`
}

type xmlTheme struct {
	Name      string        `xml:"name,attr"`
	Questions []xmlQuestion `xml:"questions>question"`
}

type xmlQuestion struct {
	Price    string     `xml:"price,attr"`
	Type     string     `xml:"type,attr"`  // v5: question type attribute
	TypeElem xmlTypeElem `xml:"type"`      // v4/classic: <type name="auction"/>
	Comments string     `xml:"info>showmanComments"`
	Params   []xmlParam `xml:"params>param"` // v5 content model
	Scenario []xmlAtom  `xml:"scenario>atom"` // classic content model
	Right    []string   `xml:"right>answer"`
	Inner    string     `xml:",innerxml"` // raw inner XML, preserved for export
}

type xmlTypeElem struct {
	Name string `xml:"name,attr"`
}

type xmlAtom struct {
	Type  string `xml:"type,attr"`
	Value string `xml:",chardata"`
}

type xmlParam struct {
	Name      string        `xml:"name,attr"`
	Type      string        `xml:"type,attr"`
	Text      string        `xml:",chardata"`
	Items     []xmlItem     `xml:"item"`
	NumberSet *xmlNumberSet `xml:"numberSet"`
	Params    []xmlParam    `xml:"param"`
}

type xmlItem struct {
	Type  string `xml:"type,attr"`
	IsRef string `xml:"isRef,attr"`
	Value string `xml:",chardata"`
}

type xmlNumberSet struct {
	Minimum string `xml:"minimum,attr"`
	Maximum string `xml:"maximum,attr"`
	Step    string `xml:"step,attr"`
}

// ---- In-memory model (display JSON + export data) ------------------------

type outItem struct {
	Kind    string `json:"kind"` // image|audio|video|text
	Text    string `json:"text,omitempty"`
	Src     string `json:"src,omitempty"`
	Name    string `json:"name,omitempty"`
	Missing bool   `json:"missing,omitempty"`
	logical string // internal: "Images/foo.jpg" for export lookup
}

type outOption struct {
	Key     string    `json:"key"`
	Content []outItem `json:"content"`
}

type Question struct {
	ID         string      `json:"id"`
	Price      int         `json:"price"`
	Type       string      `json:"type,omitempty"`
	Question   []outItem   `json:"question"`
	Answer     []outItem   `json:"answer,omitempty"`
	Right      []string    `json:"right,omitempty"`
	Comments   string      `json:"comments,omitempty"`
	AnswerType string      `json:"answerType,omitempty"`
	Options    []outOption `json:"options,omitempty"`
	PriceRange string      `json:"priceRange,omitempty"`

	inner    string   // raw inner XML for export
	rawPrice string   // original price attribute
	rawType  string   // original question type ATTRIBUTE (v5 only; empty for classic)
	logicals []string // media logical paths referenced (question+answer+options)
}

type Theme struct {
	Name      string     `json:"name"`
	Questions []Question `json:"questions"`
}

type Round struct {
	Name   string  `json:"name"`
	Type   string  `json:"type,omitempty"`
	Themes []Theme `json:"themes"`
}

// Pack is one parsed .siq, kept in memory with its zip open for media streaming.
type Pack struct {
	ID          string  `json:"id"`
	File        string  `json:"file"`
	Name        string  `json:"name"`
	Difficulty  string  `json:"difficulty,omitempty"`
	Restriction string  `json:"restriction,omitempty"`
	Date        string  `json:"date,omitempty"`
	Language    string  `json:"language,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	Logo        string  `json:"logo,omitempty"`
	Rounds      []Round `json:"rounds"`

	zr    *zip.ReadCloser      `json:"-"`
	media map[string]*zip.File `json:"-"` // decoded logical path -> zip entry
}

var folderForKind = map[string]string{
	"image": "Images",
	"audio": "Audio",
	"voice": "Audio",
	"video": "Video",
}

// normalizeType maps classic (<type name>) and v5 (type attr) question types
// to a small canonical set used for display badges.
func normalizeType(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "auction", "stake":
		return "stake"
	case "cat", "bagcat", "secret":
		return "secret"
	case "sponsored", "norisk":
		return "noRisk"
	case "stakeall":
		return "stakeAll"
	default:
		return ""
	}
}

// parseSiq opens a .siq, builds the media index and parses content.xml.
// The zip reader is kept open (Pack.zr) for on-demand media streaming/export.
func parseSiq(id, filePath string) (*Pack, error) {
	zr, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, fmt.Errorf("open siq: %w", err)
	}

	pk := &Pack{ID: id, File: filePath, zr: zr, media: map[string]*zip.File{}}
	var content []byte
	for _, f := range zr.File {
		if f.Name == "content.xml" {
			content, err = readZipFile(f)
			if err != nil {
				zr.Close()
				return nil, fmt.Errorf("read content.xml: %w", err)
			}
			continue
		}
		top := strings.SplitN(f.Name, "/", 2)[0]
		if top == "Images" || top == "Audio" || top == "Video" {
			pk.media[decodePath(f.Name)] = f
		}
	}
	if content == nil {
		zr.Close()
		return nil, fmt.Errorf("content.xml not found")
	}

	content = bytes.TrimPrefix(content, []byte{0xEF, 0xBB, 0xBF}) // strip UTF-8 BOM
	var xp xmlPackage
	if err := xml.Unmarshal(content, &xp); err != nil {
		zr.Close()
		return nil, fmt.Errorf("parse xml: %w", err)
	}

	pk.Name = xp.Name
	pk.Difficulty = xp.Difficulty
	pk.Restriction = xp.Restriction
	pk.Date = xp.Date
	pk.Language = xp.Language
	pk.Tags = xp.Tags
	if logo := strings.TrimPrefix(xp.Logo, "@"); logo != "" {
		pk.Logo = pk.resolve(logo, "image").Src
	}

	for ri, r := range xp.Rounds {
		round := Round{Name: r.Name, Type: r.Type}
		for ti, t := range r.Themes {
			theme := Theme{Name: t.Name}
			for qi, q := range t.Questions {
				theme.Questions = append(theme.Questions, pk.convertQuestion(q, ri, ti, qi))
			}
			round.Themes = append(round.Themes, theme)
		}
		pk.Rounds = append(pk.Rounds, round)
	}
	return pk, nil
}

func (pk *Pack) convertQuestion(q xmlQuestion, ri, ti, qi int) Question {
	effectiveType := q.Type
	if effectiveType == "" {
		effectiveType = q.TypeElem.Name // classic <type name="...">
	}
	oq := Question{
		ID:       fmt.Sprintf("%s::%d-%d-%d", pk.ID, ri, ti, qi),
		Type:     normalizeType(effectiveType),
		Right:    trimAll(q.Right),
		Comments: strings.TrimSpace(q.Comments),
		inner:    q.Inner,
		rawPrice: q.Price,
		rawType:  q.Type, // only the v5 attribute; classic keeps <type> in innerxml
	}
	oq.Price, _ = strconv.Atoi(strings.TrimSpace(q.Price))

	if len(q.Params) > 0 {
		// New v5 content model.
		for _, p := range q.Params {
			switch p.Name {
			case "question":
				oq.Question = pk.contentItems(p.Items)
			case "answer":
				oq.Answer = pk.contentItems(p.Items)
			case "answerType":
				oq.AnswerType = strings.TrimSpace(p.Text)
			case "answerOptions":
				for _, sub := range p.Params {
					oq.Options = append(oq.Options, outOption{Key: sub.Name, Content: pk.contentItems(sub.Items)})
				}
			case "price":
				if p.NumberSet != nil {
					ns := p.NumberSet
					oq.PriceRange = fmt.Sprintf("%s–%s (шаг %s)", ns.Minimum, ns.Maximum, ns.Step)
				}
			}
		}
	} else {
		// Classic content model: atoms split by a marker into question/answer.
		afterMarker := false
		for _, a := range q.Scenario {
			item, isMarker := pk.atomItem(a)
			if isMarker {
				afterMarker = true
				continue
			}
			if item.Kind == "" {
				continue
			}
			if afterMarker {
				oq.Answer = append(oq.Answer, item)
			} else {
				oq.Question = append(oq.Question, item)
			}
		}
	}

	// Collect referenced media (for export bundling).
	collect := func(items []outItem) {
		for _, it := range items {
			if it.logical != "" {
				oq.logicals = append(oq.logicals, it.logical)
			}
		}
	}
	collect(oq.Question)
	collect(oq.Answer)
	for _, o := range oq.Options {
		collect(o.Content)
	}
	return oq
}

// atomItem converts a classic <atom> to an outItem. The second return value is
// true for a marker atom (question/answer separator), which carries no content.
func (pk *Pack) atomItem(a xmlAtom) (outItem, bool) {
	t := strings.ToLower(strings.TrimSpace(a.Type))
	if t == "marker" {
		return outItem{}, true
	}
	val := strings.TrimSpace(a.Value)
	switch t {
	case "", "text", "say":
		if val == "" {
			return outItem{}, false
		}
		return outItem{Kind: "text", Text: val}, false
	case "image", "voice", "video":
		kind := t
		if kind == "voice" {
			kind = "audio"
		}
		ref := strings.TrimPrefix(val, "@")
		item := pk.resolve(ref, t) // folder lookup uses the raw atom type (voice→Audio)
		item.Kind = kind
		return item, false
	default:
		if val == "" {
			return outItem{}, false
		}
		return outItem{Kind: "text", Text: val}, false
	}
}

func (pk *Pack) contentItems(items []xmlItem) []outItem {
	var out []outItem
	for _, it := range items {
		kind := strings.ToLower(strings.TrimSpace(it.Type))
		val := strings.TrimSpace(it.Value)
		isRef := strings.EqualFold(strings.TrimSpace(it.IsRef), "true")
		if kind == "" || kind == "text" || kind == "say" {
			if val != "" {
				out = append(out, outItem{Kind: "text", Text: val})
			}
			continue
		}
		if isRef {
			item := pk.resolve(val, kind)
			item.Kind = kind
			out = append(out, item)
		} else if val != "" {
			out = append(out, outItem{Kind: "text", Text: val})
		}
	}
	return out
}

func (pk *Pack) resolve(ref, kind string) outItem {
	ref = strings.TrimSpace(ref)
	item := outItem{Name: ref}
	folder := folderForKind[kind]
	if folder == "" {
		folder = "Images"
	}
	logical := folder + "/" + ref
	if _, ok := pk.media[logical]; !ok {
		if _, ok2 := pk.media[folder+"/"+decodePath(ref)]; ok2 {
			logical = folder + "/" + decodePath(ref)
		} else {
			item.Missing = true
			return item
		}
	}
	item.logical = logical
	item.Src = "/media/" + pk.ID + "?f=" + url.QueryEscape(logical)
	return item
}

// mediaBytes reads a referenced media file from the pack's zip.
func (pk *Pack) mediaBytes(logical string) (*zip.File, []byte, error) {
	f, ok := pk.media[logical]
	if !ok {
		return nil, nil, fmt.Errorf("media not found: %s", logical)
	}
	b, err := readZipFile(f)
	return f, b, err
}

// selectedRounds returns rounds/themes containing only questions whose IDs are
// in `sel`, preserving original structure and dropping empties.
func (pk *Pack) selectedRounds(sel map[string]bool) []Round {
	var rounds []Round
	for _, r := range pk.Rounds {
		var themes []Theme
		for _, t := range r.Themes {
			var qs []Question
			for _, q := range t.Questions {
				if sel[q.ID] {
					qs = append(qs, q)
				}
			}
			if len(qs) > 0 {
				themes = append(themes, Theme{Name: t.Name, Questions: qs})
			}
		}
		if len(themes) > 0 {
			rounds = append(rounds, Round{Name: r.Name, Type: r.Type, Themes: themes})
		}
	}
	return rounds
}

// ---- helpers -------------------------------------------------------------

func readZipFile(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

// decodePath percent-decodes a zip entry name (SIGame stores media with
// URI-escaped names; content.xml references the decoded names).
func decodePath(name string) string {
	if dec, err := url.PathUnescape(name); err == nil {
		return dec
	}
	return name
}

func trimAll(ss []string) []string {
	var out []string
	for _, s := range ss {
		if t := strings.TrimSpace(s); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// splitLogical splits "Images/foo bar.jpg" into folder and base name.
func splitLogical(logical string) (folder, name string) {
	return path.Dir(logical), path.Base(logical)
}
