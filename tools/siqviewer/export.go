package main

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"net/url"
	"path"
	"strings"
	"time"
)

const siqNamespace = "https://github.com/VladimirKhil/SI/blob/master/assets/siq_5.xsd"

// exportFile is one media entry destined for the exported package.
type exportFile struct {
	logical string // decoded logical path in the new pack, e.g. "Images/foo.jpg"
	entry   string // zip entry name (percent-encoded) to store under
	data    []byte
	hash    string // uppercase SHA-256 hex
}

type exportResult struct {
	Zip       []byte
	Questions int
	Media     int
	Missing   []string // media referenced but absent from source archives
	Warnings  []string // structural notes (e.g. a theme short of questions)
}

// outQ/outTh/outRd are the neutral shape fed to the assembler: a question with
// an explicit board price and its owning pack (for media lookup), grouped into
// themes and rounds. Both selection-export and rebuild produce this shape.
type outQ struct {
	pk       *Pack
	q        Question
	priceStr string
	ext      map[string][]byte // logical -> bytes for media not from a source pack (disk)
}
type outTh struct {
	name string
	qs   []outQ
}
type outRd struct {
	name  string
	rtype string
	qsThemes []outTh
}

// buildSIQ assembles a new .siq from selected question IDs, preserving each
// pack's original round/theme structure and prices.
func buildSIQ(packName string, packs []*Pack, sel map[string]bool) (*exportResult, error) {
	var rounds []outRd
	for _, pk := range packs {
		for _, r := range pk.selectedRounds(sel) {
			or := outRd{name: r.Name, rtype: r.Type}
			for _, t := range r.Themes {
				ot := outTh{name: t.Name}
				for _, q := range t.Questions {
					ot.qs = append(ot.qs, outQ{pk: pk, q: q, priceStr: q.rawPrice})
				}
				or.qsThemes = append(or.qsThemes, ot)
			}
			rounds = append(rounds, or)
		}
	}
	return assembleSIQ(packName, rounds)
}

// assembleSIQ builds the .siq zip from neutral rounds: it emits content.xml,
// bundles referenced media (deduping identical files, renaming name-collisions),
// and writes the <files> manifest with SHA-256 hashes.
func assembleSIQ(packName string, rounds []outRd) (*exportResult, error) {
	res := &exportResult{}
	files := map[string]*exportFile{} // logical -> file (in the export)
	claimed := map[string]string{}    // logical -> owning hash

	var roundsXML strings.Builder
	roundsXML.WriteString("<rounds>")
	for _, r := range rounds {
		if len(r.qsThemes) == 0 {
			continue
		}
		roundsXML.WriteString("<round name=\"" + attr(r.name) + "\"")
		if r.rtype != "" {
			roundsXML.WriteString(" type=\"" + attr(r.rtype) + "\"")
		}
		roundsXML.WriteString("><themes>")
		for _, t := range r.qsThemes {
			roundsXML.WriteString("<theme name=\"" + attr(t.name) + "\"><questions>")
			for _, oq := range t.qs {
				res.Questions++
				renames := map[string]string{} // old filename -> new filename

				for _, logical := range oq.q.logicals {
					var data []byte
					srcEntry := "" // empty for disk media (no source zip entry)
					if b, ok := oq.ext[logical]; ok {
						data = b
					} else {
						f, b, err := oq.pk.mediaBytes(logical)
						if err != nil {
							res.Missing = append(res.Missing, oq.pk.ID+":"+logical)
							continue
						}
						data, srcEntry = b, f.Name
					}
					h := hashHex(data)
					exportLogical := logical
					if owner, ok := claimed[logical]; ok {
						if owner != h {
							exportLogical = uniqueLogical(logical, claimed)
							_, oldName := splitLogical(logical)
							_, newName := splitLogical(exportLogical)
							renames[oldName] = newName
						} else {
							continue // identical file already included
						}
					}
					claimed[exportLogical] = h
					files[exportLogical] = &exportFile{
						logical: exportLogical,
						entry:   entryName(exportLogical, srcEntry, srcEntry != "" && exportLogical == logical),
						data:    data,
						hash:    h,
					}
				}

				inner := oq.q.inner
				for oldName, newName := range renames {
					inner = strings.ReplaceAll(inner, ">"+oldName+"<", ">"+newName+"<")
					inner = strings.ReplaceAll(inner, ">@"+oldName+"<", ">@"+newName+"<")
				}
				roundsXML.WriteString("<question price=\"" + attr(oq.priceStr) + "\"")
				if oq.q.rawType != "" {
					roundsXML.WriteString(" type=\"" + attr(oq.q.rawType) + "\"")
				}
				roundsXML.WriteString(">" + inner + "</question>")
			}
			roundsXML.WriteString("</questions></theme>")
		}
		roundsXML.WriteString("</themes></round>")
	}
	roundsXML.WriteString("</rounds>")

	if res.Questions == 0 {
		return nil, fmt.Errorf("не выбрано ни одного вопроса")
	}

	var filesXML strings.Builder
	filesXML.WriteString("<files>")
	for _, logical := range sortedKeys(files) {
		f := files[logical]
		filesXML.WriteString("<file name=\"" + attr(f.logical) + "\" hash=\"" + f.hash + "\" />")
		res.Media++
	}
	filesXML.WriteString("</files>")

	var head strings.Builder
	head.WriteString(`<?xml version="1.0" encoding="utf-8"?>`)
	head.WriteString("<package name=\"" + attr(packName) + "\" version=\"5\" id=\"" + newGUID() +
		"\" date=\"" + time.Now().Format("02.01.2006") + "\" difficulty=\"5\" language=\"ru-RU\" xmlns=\"" + siqNamespace + "\">")
	head.WriteString("<tags><tag>Сборка</tag></tags>")
	head.WriteString(filesXML.String())
	head.WriteString(roundsXML.String())
	head.WriteString("</package>")

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	cw, err := zw.Create("content.xml")
	if err != nil {
		return nil, err
	}
	if _, err := cw.Write([]byte(head.String())); err != nil {
		return nil, err
	}
	for _, logical := range sortedKeys(files) {
		f := files[logical]
		w, err := zw.Create(f.entry)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(f.data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	res.Zip = buf.Bytes()
	return res, nil
}

// entryName returns the zip entry name to store a media file under. When the
// name is unchanged we reuse the source's original (percent-encoded) entry;
// otherwise we percent-encode the new logical path.
func entryName(logical, sourceEntry string, unchanged bool) string {
	if unchanged {
		return sourceEntry
	}
	folder, name := splitLogical(logical)
	return folder + "/" + url.PathEscape(name)
}

// uniqueLogical produces a logical path not present in `claimed`, by inserting
// a " (n)" suffix before the extension.
func uniqueLogical(logical string, claimed map[string]string) string {
	folder, name := splitLogical(logical)
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 2; ; i++ {
		cand := folder + "/" + fmt.Sprintf("%s (%d)%s", stem, i, ext)
		if _, ok := claimed[cand]; !ok {
			return cand
		}
	}
}

func hashHex(b []byte) string {
	sum := sha256.Sum256(b)
	return strings.ToUpper(fmt.Sprintf("%x", sum[:]))
}

func newGUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

var attrReplacer = strings.NewReplacer(
	"&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;",
)

func attr(s string) string { return attrReplacer.Replace(s) }
