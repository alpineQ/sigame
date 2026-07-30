// Command siqviewer is a local web app for browsing SIGame .siq packs (SIQ v5),
// marking individual questions, and exporting the selection as a brand-new .siq.
//
//	go run ./tools/siqviewer -dir <folder-with-siq> [-addr :8091] [-out <export-dir>]
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type server struct {
	packs   []*Pack          // ordered
	byID    map[string]*Pack
	outDir  string
}

func main() {
	log.SetFlags(0)
	if len(os.Args) > 1 && os.Args[1] == "rebuild" {
		runRebuild(os.Args[2:])
		return
	}
	// Defaults are chosen so the .exe works by a plain double-click: it scans
	// its OWN folder for .siq files, saves exports next to itself, and opens
	// the browser automatically. Flags remain available for other setups.
	dir := flag.String("dir", "", "folder to scan for .siq files (default: the app's own folder)")
	addr := flag.String("addr", ":8092", "HTTP listen address")
	out := flag.String("out", "", "directory to save exported packs (default: <dir>/_selected)")
	noOpen := flag.Bool("no-open", false, "do not open the browser automatically")
	flag.Parse()

	baseDir := *dir
	if baseDir == "" {
		baseDir = appDir()
	}
	outDir := *out
	if outDir == "" {
		outDir = filepath.Join(baseDir, "_selected")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		fatal("Не удалось создать папку для экспорта: %v", err)
	}

	srv := &server{byID: map[string]*Pack{}, outDir: outDir}
	if err := srv.load(baseDir); err != nil {
		fatal("Не удалось прочитать папку %s: %v", baseDir, err)
	}
	if len(srv.packs) == 0 {
		fatal("В папке нет файлов .siq:\n  %s\n\nПоложите .exe рядом с паками (.siq) и запустите снова.", baseDir)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", srv.handleIndex)
	mux.HandleFunc("/api/packs", srv.handlePacks)
	mux.HandleFunc("/api/pack/", srv.handlePack)
	mux.HandleFunc("/media/", srv.handleMedia)
	mux.HandleFunc("/api/export", srv.handleExport)
	mux.Handle("/downloads/", http.StripPrefix("/downloads/", http.FileServer(http.Dir(outDir))))

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		fatal("Не удалось занять адрес %s: %v\n\nВозможно, приложение уже запущено в другом окне.", *addr, err)
	}
	url := "http://localhost" + *addr + "/"

	fmt.Printf("Загружено паков: %d (из %s)\n", len(srv.packs), baseDir)
	for _, p := range srv.packs {
		fmt.Printf("  • %-28s %q\n", p.File, p.Name)
	}
	fmt.Printf("Экспорт сохраняется в: %s\n", outDir)
	fmt.Printf("\nОткрыто: %s\n(не закрывайте это окно, пока работаете; закрыть — Ctrl+C)\n", url)

	if !*noOpen {
		go openBrowser(url)
	}
	if err := http.Serve(ln, mux); err != nil {
		fatal("Ошибка сервера: %v", err)
	}
}

// runRebuild splits a source .siq into the files described by rebuildPlans().
//
//	siqviewer rebuild -in <src.siq> [-out <папка>]
func runRebuild(argv []string) {
	fs := flag.NewFlagSet("rebuild", flag.ExitOnError)
	in := fs.String("in", "", "исходный .siq (отобранный пак)")
	out := fs.String("out", "", "папка для результатов (по умолчанию рядом с исходником)")
	media := fs.String("media", ".", "папка с картинками для дописанных вопросов")
	fs.Parse(argv)
	if *in == "" {
		fatal("Укажите исходный файл: siqviewer rebuild -in <файл.siq>")
	}
	outDir := *out
	if outDir == "" {
		outDir = filepath.Dir(*in)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		fatal("Не удалось создать папку %s: %v", outDir, err)
	}

	src, err := parseSiq("src", *in)
	if err != nil {
		fatal("Не удалось прочитать %s: %v", *in, err)
	}

	total := 0
	for _, pp := range rebuildPlans() {
		res, err := buildRebuild(src, pp, *media)
		if err != nil {
			fatal("Пересборка %q не удалась: %v", pp.name, err)
		}
		dst := filepath.Join(outDir, pp.file)
		if err := os.WriteFile(dst, res.Zip, 0o644); err != nil {
			fatal("Не удалось записать %s: %v", dst, err)
		}
		total += res.Questions

		fmt.Printf("Готово: %s\n", dst)
		fmt.Printf("  вопросов: %d · медиа: %d · %.1f МБ\n", res.Questions, res.Media, float64(len(res.Zip))/1048576)
		for _, wmsg := range res.Warnings {
			fmt.Printf("  ⚠ %s\n", wmsg)
		}
		if len(res.Missing) > 0 {
			fmt.Printf("  ⚠ пропущено медиа: %d\n", len(res.Missing))
		}
	}
	fmt.Printf("\nВсего вопросов: %d\n", total)
}

// appDir returns the folder containing the running executable (falls back to
// the current working directory).
func appDir() string {
	exe, err := os.Executable()
	if err != nil {
		if wd, err := os.Getwd(); err == nil {
			return wd
		}
		return "."
	}
	return filepath.Dir(exe)
}

// openBrowser launches the default web browser at url (Windows-friendly).
func openBrowser(url string) {
	time.Sleep(600 * time.Millisecond)
	_ = exec.Command("cmd", "/c", "start", "", url).Start()
}

// fatal prints a message and waits for Enter so the console window does not
// vanish instantly when the app is started by a double-click.
func fatal(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "\n"+format+"\n", a...)
	fmt.Fprint(os.Stderr, "\nНажмите Enter, чтобы закрыть…")
	bufio.NewReader(os.Stdin).ReadString('\n')
	os.Exit(1)
}

func (s *server) load(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".siq") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)
	for _, name := range files {
		id := s.uniqueID(slug(strings.TrimSuffix(name, filepath.Ext(name))))
		full := filepath.Join(dir, name)
		pk, err := parseSiq(id, full)
		if err != nil {
			log.Printf("skip %s: %v", name, err)
			continue
		}
		pk.File = name
		s.packs = append(s.packs, pk)
		s.byID[id] = pk
	}
	return nil
}

func (s *server) uniqueID(base string) string {
	if base == "" {
		base = "pack"
	}
	id := base
	for i := 2; ; i++ {
		if _, ok := s.byID[id]; !ok {
			return id
		}
		id = fmt.Sprintf("%s-%d", base, i)
	}
}

// ---- handlers ------------------------------------------------------------

func (s *server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(htmlTemplate))
}

type packSummary struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	File      string   `json:"file"`
	Rounds    int      `json:"rounds"`
	Themes    int      `json:"themes"`
	Questions int      `json:"questions"`
	Tags      []string `json:"tags,omitempty"`
	Logo      string   `json:"logo,omitempty"`
}

func (s *server) handlePacks(w http.ResponseWriter, r *http.Request) {
	var list []packSummary
	for _, p := range s.packs {
		ps := packSummary{ID: p.ID, Name: p.Name, File: p.File, Tags: p.Tags, Logo: p.Logo, Rounds: len(p.Rounds)}
		for _, rd := range p.Rounds {
			ps.Themes += len(rd.Themes)
			for _, t := range rd.Themes {
				ps.Questions += len(t.Questions)
			}
		}
		list = append(list, ps)
	}
	writeJSON(w, list)
}

func (s *server) handlePack(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/pack/")
	pk, ok := s.byID[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, pk)
}

func (s *server) handleMedia(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/media/")
	pk, ok := s.byID[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	logical := r.URL.Query().Get("f")
	f, data, err := pk.mediaBytes(logical)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if ct := contentType(f.Name); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Write(data)
}

type exportReq struct {
	Name string   `json:"name"`
	IDs  []string `json:"ids"`
}

func (s *server) handleExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	var req exportReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "Отобранный пак"
	}
	sel := map[string]bool{}
	for _, id := range req.IDs {
		sel[id] = true
	}

	res, err := buildSIQ(name, s.packs, sel)
	if err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	fname := slug(name) + ".siq"
	dest := filepath.Join(s.outDir, fname)
	if _, err := os.Stat(dest); err == nil {
		fname = slug(name) + "-" + time.Now().Format("150405") + ".siq"
		dest = filepath.Join(s.outDir, fname)
	}
	if err := os.WriteFile(dest, res.Zip, 0o644); err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	writeJSON(w, map[string]any{
		"ok":          true,
		"path":        dest,
		"file":        fname,
		"downloadURL": "/downloads/" + fname,
		"questions":   res.Questions,
		"media":       res.Media,
		"sizeBytes":   len(res.Zip),
		"missing":     res.Missing,
	})
}

// ---- small helpers -------------------------------------------------------

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}

func slug(s string) string {
	s = strings.TrimSpace(s)
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' ||
			r == '"' || r == '<' || r == '>' || r == '|':
			b.WriteByte('_')
		case r == ' ':
			b.WriteByte('_')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "pack"
	}
	return out
}

func contentType(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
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
	case ".opus":
		return "audio/ogg"
	case ".ogg":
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
