package main

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func TestLobbyAndThemeIntro(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		theme := func(name string) PackTheme {
			return PackTheme{Name: name, Questions: []PackQuestion{{Text: "Question", Price: 100}}}
		}
		g := NewGame(Pack{Rounds: []PackRound{
			{Name: "Round", Themes: []PackTheme{theme("A"), theme("B"), theme("C"), theme("D"), theme("E"), theme("F"), theme("G")}},
			{Name: "Final", Final: true, Themes: []PackTheme{theme("H")}},
		}}, 30000, 15000, "key")
		player := g.addOrReconnect("Player", "")
		host := &Conn{role: "host"}
		action := func(c *Conn, name string) {
			g.handle(c, []byte(`{"t":"host","action":{"a":"`+name+`","index":1}}`))
		}
		action(&Conn{role: "screen"}, "startGame")
		action(&Conn{role: "player", playerID: player.ID}, "startGame")
		action(host, "pick")
		action(host, "gotoRound")
		for _, c := range []*Conn{host, {role: "screen"}, {role: "player", playerID: player.ID}} {
			st := g.buildState(c.role == "host", c.playerID)
			if st.Started || st.Intro != nil || len(st.Rounds)+len(st.Board) != 0 || st.Final != nil || g.current != nil || g.roundIndex != 0 {
				t.Fatal("lobby exposed game or accepted a premature action")
			}
			if len(st.Players) != 1 || !st.Players[0].Connected {
				t.Fatal("missing connected player")
			}
		}

		action(host, "startGame")
		for i, names := range [][]string{{"A", "B", "C", "D", "E", "F"}, {"G"}, {"H"}} {
			action(host, "startGame")
			action(host, "pick")
			action(host, "gotoRound")
			st := g.buildState(false, player.ID)
			if !st.Started || st.Intro == nil || st.Intro.Number != i+1 || st.Intro.Total != 3 || !slices.Equal(st.Intro.Themes, names) {
				t.Fatalf("unexpected slide %d: %+v", i+1, st.Intro)
			}
			if len(st.Board) != 0 || g.current != nil || g.roundIndex != 0 {
				t.Fatal("board opened during intro")
			}
			time.Sleep(4 * time.Second)
			synctest.Wait()
		}
		if st := g.buildState(true, ""); st.Intro != nil || len(st.Board) != 7 || st.RoundIndex != 0 {
			t.Fatal("first board did not open")
		}
		action(host, "pick")
		if g.current == nil {
			t.Fatal("first question not selectable")
		}
		action(host, "resetGame")
		action(host, "startGame")
		time.Sleep(time.Second)
		action(host, "resetGame")
		action(host, "startGame")
		time.Sleep(3500 * time.Millisecond)
		synctest.Wait()
		if st := g.buildState(false, ""); st.Intro == nil || st.Intro.Number != 1 {
			t.Fatal("stale timer advanced new game")
		}
		action(host, "skipIntro")
		if st := g.buildState(false, ""); st.Intro != nil || len(st.Board) == 0 {
			t.Fatal("skip did not open board")
		}
		action(host, "resetGame")
		time.Sleep(5 * time.Second)
		if st := g.buildState(false, ""); st.Started || st.Intro != nil || len(st.Players) != 1 {
			t.Fatal("reset did not return players to lobby")
		}
	})
}

func TestJoinIP(t *testing.T) {
	if got := joinIP([]string{"127.0.0.1", "169.254.1.1", "10.1.0.13", "192.168.1.50"}); got != "192.168.1.50" {
		t.Fatal(got)
	}
	if got := joinIP([]string{"::1", "127.0.0.1", "169.254.1.1"}); got != "" {
		t.Fatal(got)
	}
}
