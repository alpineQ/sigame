package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestWebMOnlyForCurrentPack(t *testing.T) {
	dir := t.TempDir()
	for _, file := range []string{"clip.mp4.webm", "other.mp4.webm"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte("webm"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	media := map[string][]byte{"clip.mp4": []byte("original"), "missing.mp4": []byte("video")}
	loadWebM(media, dir)
	if len(media) != 3 || string(media["clip.mp4"]) != "original" {
		t.Fatal("unexpected media or original replaced")
	}
	req := httptest.NewRequest("GET", "/media/clip.mp4.webm", nil)
	req.Header.Set("Range", "bytes=0-1")
	w := httptest.NewRecorder()
	mediaHandler(media)(w, req)
	if w.Code != 206 || w.Header().Get("Content-Type") != "video/webm" || w.Body.String() != "we" {
		t.Fatalf("WebM range: %d %v %q", w.Code, w.Header(), w.Body.String())
	}
}

func TestTVMedia(t *testing.T) {
	dir := t.TempDir()
	for _, id := range []string{"clip.mp4", "other.mp4"} {
		if err := os.Mkdir(filepath.Join(dir, id), 0700); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"0.jpg", "sound.mp3", "frames.json", "extra.jpg"} {
			if err := os.WriteFile(filepath.Join(dir, id, name), []byte("data"), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	serve := tvMediaHandler(map[string][]byte{"clip.mp4": nil}, dir)
	for _, tc := range []struct {
		file   string
		status int
	}{
		{"clip.mp4/0.jpg", 200},
		{"clip.mp4/frames.json", 200},
		{"clip.mp4/sound.mp3", 206},
		{"clip.mp4/extra.jpg", 404},
		{"clip.mp4/1.jpg", 404},
		{"other.mp4/0.jpg", 404},
		{"clip.mp4/../other.mp4/0.jpg", 404},
	} {
		req := httptest.NewRequest("GET", "/tv/"+tc.file, nil)
		if tc.status == 206 {
			req.Header.Set("Range", "bytes=0-1")
		}
		w := httptest.NewRecorder()
		serve(w, req)
		if w.Code != tc.status {
			t.Errorf("%s: got %d, want %d", tc.file, w.Code, tc.status)
		}
	}
}

func TestMediaRequests(t *testing.T) {
	data := []byte("0123456789")
	serve := mediaHandler(map[string][]byte{"clip.mp4": data, "song.mp3": data})
	for _, tc := range []struct {
		method, id, byteRange  string
		status                 int
		mime, size, part, body string
	}{
		{"GET", "clip.mp4", "bytes=0-1", 206, "video/mp4", "2", "bytes 0-1/10", "01"},
		{"GET", "song.mp3", "bytes=6-", 206, "audio/mpeg", "4", "bytes 6-9/10", "6789"},
		{"GET", "clip.mp4", "bytes=-3", 206, "video/mp4", "3", "bytes 7-9/10", "789"},
		{"HEAD", "clip.mp4", "", 200, "video/mp4", "10", "", ""},
		{"GET", "song.mp3", "", 200, "audio/mpeg", "10", "", "0123456789"},
	} {
		req := httptest.NewRequest(tc.method, "/media/"+tc.id, nil)
		if tc.byteRange != "" {
			req.Header.Set("Range", tc.byteRange)
		}
		w := httptest.NewRecorder()
		serve(w, req)
		h := w.Header()
		if w.Code != tc.status || h.Get("Content-Type") != tc.mime ||
			h.Get("Accept-Ranges") != "bytes" || h.Get("Content-Length") != tc.size ||
			h.Get("Content-Range") != tc.part || w.Body.String() != tc.body {
			t.Errorf("%s %s %s: got %d %v %q", tc.method, tc.id, tc.byteRange, w.Code, h, w.Body.String())
		}
	}
	for id, status := range map[string]int{"clip.mp4": http.StatusRequestedRangeNotSatisfiable, "missing.mp3": http.StatusNotFound} {
		req := httptest.NewRequest("GET", "/media/"+id, nil)
		req.Header.Set("Range", "bytes=10-")
		w := httptest.NewRecorder()
		serve(w, req)
		if w.Code != status {
			t.Errorf("%s: got %d, want %d", id, w.Code, status)
		}
	}
}

func TestQuestionGallery(t *testing.T) {
	p := interactiveFixture(t)
	q := p.Rounds[0].Themes[0].Questions[0]
	q.Images = []string{"left.jpg", "middle.jpg", "right.jpg"}
	q.Image = q.Images[0]
	q.Modifier = "allPlay"
	g, id, _ := playQuestion(t, q)
	view := g.buildCurrent(false, id)
	if len(view.Images) != 3 || view.Images[0] != view.Image || len(view.Options) != 2 {
		t.Fatal("choice question lost images or options")
	}
	if mediaContentType("photo.avif") != "image/avif" {
		t.Fatal("missing AVIF content type")
	}
}

func TestFinalMediaVisibility(t *testing.T) {
	q := PackQuestion{Video: "question.mp4", AnswerVideo: "answer.mp4", AnswerImages: []string{"answer.jpg"}}
	theme := PackTheme{Questions: []PackQuestion{q}}
	round := PackRound{Final: true, Themes: []PackTheme{theme}}
	g := NewGame(Pack{Rounds: []PackRound{round}}, 30000, 15000, "host")
	if view := g.buildFinal(false, ""); view.Video != "" || view.AnswerVideo != "" {
		t.Fatal("media leaked during wagers")
	}
	g.revealFinalQuestion()
	if view := g.buildFinal(false, ""); view.Video != q.Video || view.AnswerVideo != "" || len(view.AnswerImages) != 0 {
		t.Fatal("unexpected question media")
	}
	g.toJudging()
	if view := g.buildFinal(false, ""); view.AnswerVideo != "" || len(view.AnswerImages) != 0 {
		t.Fatal("answer media leaked before reveal")
	}
	g.revealFinalAnswer()
	if view := g.buildFinal(false, ""); view.AnswerVideo != q.AnswerVideo || len(view.AnswerImages) != 1 {
		t.Fatal("missing answer media")
	}
}
