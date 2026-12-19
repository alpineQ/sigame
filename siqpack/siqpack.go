// Package siqpack parses SIGame .siq question packages (both the classic v4
// <scenario>/<atom> model and the v5 <params>/<item> model) into a neutral,
// play-oriented structure, and streams referenced media straight from the
// archive. It is used by the game engine to run .siq packs natively.
package siqpack

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
)

// Item is one piece of question or answer content.
type Item struct {
	Kind string // "image" | "audio" | "video" | "text"
	Text string // for Kind=="text"
	Ref  string // logical media path ("Images/foo.jpg"); empty if missing/text
}

// Question in neutral form.
type Question struct {
	Price      int
	Type       string // normalized: "secret" | "stake" | "noRisk" | "stakeAll" | ""
	Question   []Item
	Answer     []Item
	Right      []string
	Comments   string
	AnswerType string
	Options    []Option
	Duration   int
	Deviation  float64
}

type Option struct {
	Key  string `json:"key"`
	Text string `json:"text"`
}

type Theme struct {
	Name      string
	Questions []Question
}

type Round struct {
	Name   string
	Final  bool
	Themes []Theme
}

// Package is a parsed .siq kept open for on-demand media streaming.
type Package struct {
	Name   string
	Tags   []string
	Rounds []Round

	zr    *zip.ReadCloser
	media map[string]*zip.File // decoded logical path -> entry
}

// ---- XML model (subset) --------------------------------------------------

type xmlPackage struct {
	XMLName xml.Name   `xml:"package"`
	Name    string     `xml:"name,attr"`
	Tags    []string   `xml:"tags>tag"`
	Rounds  []xmlRound `xml:"rounds>round"`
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
	Price    string      `xml:"price,attr"`
	Type     string      `xml:"type,attr"`
	TypeElem xmlTypeElem `xml:"type"`
	Comments string      `xml:"info>showmanComments"`
	Params   []xmlParam  `xml:"params>param"`
	Scenario []xmlAtom   `xml:"scenario>atom"`
	Right    []string    `xml:"right>answer"`
}
type xmlTypeElem struct {
	Name string `xml:"name,attr"`
}
type xmlAtom struct {
	Type  string `xml:"type,attr"`
	Value string `xml:",chardata"`
}
type xmlParam struct {
	Name     string     `xml:"name,attr"`
	Type     string     `xml:"type,attr"`
	Text     string     `xml:",chardata"`
	Items    []xmlItem  `xml:"item"`
	Children []xmlParam `xml:"param"`
}
type xmlItem struct {
	Type  string `xml:"type,attr"`
	IsRef string `xml:"isRef,attr"`
	Value string `xml:",chardata"`
}

var folderForKind = map[string]string{
	"image": "Images",
	"audio": "Audio",
	"voice": "Audio",
	"video": "Video",
}

// Open parses a .siq file and indexes its media. The archive is kept open for
// media streaming; call Close when done.
func Open(path string) (*Package, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("open siq: %w", err)
	}
	p := &Package{zr: zr, media: map[string]*zip.File{}}
	var content []byte
	for _, f := range zr.File {
		if f.Name == "content.xml" {
			content, err = readZip(f)
			if err != nil {
				zr.Close()
				return nil, err
			}
			continue
		}
		top := strings.SplitN(f.Name, "/", 2)[0]
		if top == "Images" || top == "Audio" || top == "Video" {
			p.media[decodePath(f.Name)] = f
		}
	}
	if content == nil {
		zr.Close()
		return nil, fmt.Errorf("content.xml not found")
	}

	content = bytes.TrimPrefix(content, []byte{0xEF, 0xBB, 0xBF})
	var xp xmlPackage
	if err := xml.Unmarshal(content, &xp); err != nil {
		zr.Close()
		return nil, fmt.Errorf("parse content.xml: %w", err)
	}

	p.Name = xp.Name
	p.Tags = xp.Tags
	for _, r := range xp.Rounds {
		round := Round{Name: r.Name, Final: strings.EqualFold(r.Type, "final")}
		for _, t := range r.Themes {
			theme := Theme{Name: strings.TrimSpace(t.Name)}
			for _, q := range t.Questions {
				theme.Questions = append(theme.Questions, p.convert(q))
			}
			round.Themes = append(round.Themes, theme)
		}
		p.Rounds = append(p.Rounds, round)
	}
	return p, nil
}

func (p *Package) convert(q xmlQuestion) Question {
	effective := q.Type
	if effective == "" {
		effective = q.TypeElem.Name
	}
	oq := Question{
		Type:     normalizeType(effective),
		Right:    trimAll(q.Right),
		Comments: strings.TrimSpace(q.Comments),
	}
	oq.Price, _ = strconv.Atoi(strings.TrimSpace(q.Price))

	if len(q.Params) > 0 {
		for _, pm := range q.Params {
			switch pm.Name {
			case "question":
				oq.Question = p.items(pm.Items)
			case "answer":
				oq.Answer = p.items(pm.Items)
			case "answerDuration":
				if seconds, err := strconv.Atoi(strings.TrimSpace(pm.Text)); err == nil && seconds > 0 && seconds <= 86400 {
					oq.Duration = seconds
				}
			case "answerType":
				oq.AnswerType = strings.TrimSpace(pm.Text)
			case "answerDeviation":
				oq.Deviation, _ = strconv.ParseFloat(strings.TrimSpace(pm.Text), 64)
			case "answerOptions":
				for _, opt := range pm.Children {
					var lines []string
					for _, item := range p.items(opt.Items) {
						if item.Kind == "text" {
							lines = append(lines, item.Text)
						}
					}
					if opt.Name != "" && len(lines) > 0 {
						oq.Options = append(oq.Options, Option{Key: opt.Name, Text: strings.Join(lines, "\n")})
					}
				}
			}
		}
	} else {
		afterMarker := false
		for _, a := range q.Scenario {
			it, isMarker := p.atom(a)
			if isMarker {
				afterMarker = true
				continue
			}
			if it.Kind == "" {
				continue
			}
			if afterMarker {
				oq.Answer = append(oq.Answer, it)
			} else {
				oq.Question = append(oq.Question, it)
			}
		}
	}
	return oq
}

func (p *Package) items(items []xmlItem) []Item {
	var out []Item
	for _, it := range items {
		kind := strings.ToLower(strings.TrimSpace(it.Type))
		val := strings.TrimSpace(it.Value)
		if kind == "" || kind == "text" || kind == "say" {
			if val != "" {
				out = append(out, Item{Kind: "text", Text: val})
			}
			continue
		}
		if strings.EqualFold(strings.TrimSpace(it.IsRef), "true") {
			out = append(out, p.mediaItem(kind, val))
		} else if val != "" {
			out = append(out, Item{Kind: "text", Text: val})
		}
	}
	return out
}

func (p *Package) atom(a xmlAtom) (Item, bool) {
	t := strings.ToLower(strings.TrimSpace(a.Type))
	if t == "marker" {
		return Item{}, true
	}
	val := strings.TrimSpace(a.Value)
	switch t {
	case "", "text", "say":
		if val == "" {
			return Item{}, false
		}
		return Item{Kind: "text", Text: val}, false
	case "image", "voice", "video":
		return p.mediaItem(t, strings.TrimPrefix(val, "@")), false
	default:
		if val == "" {
			return Item{}, false
		}
		return Item{Kind: "text", Text: val}, false
	}
}

// mediaItem resolves a media reference to a logical path present in the archive.
func (p *Package) mediaItem(kind, ref string) Item {
	outKind := kind
	if outKind == "voice" {
		outKind = "audio"
	}
	folder := folderForKind[kind]
	if folder == "" {
		folder = "Images"
	}
	ref = strings.TrimSpace(ref)
	logical := folder + "/" + ref
	if _, ok := p.media[logical]; !ok {
		if _, ok2 := p.media[folder+"/"+decodePath(ref)]; ok2 {
			logical = folder + "/" + decodePath(ref)
		} else {
			return Item{Kind: outKind} // missing media
		}
	}
	return Item{Kind: outKind, Ref: logical}
}

// Media returns the bytes of a media file by its logical path (Item.Ref).
func (p *Package) Media(ref string) ([]byte, error) {
	f, ok := p.media[ref]
	if !ok {
		return nil, fmt.Errorf("media not found: %s", ref)
	}
	return readZip(f)
}

func (p *Package) Close() error { return p.zr.Close() }

// ---- helpers -------------------------------------------------------------

func normalizeType(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "forall":
		return "forAll"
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

func readZip(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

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
