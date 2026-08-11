//go:build ignore

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/gorilla/websocket"
)

type apiResp struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

type loginData struct {
	Token        string `json:"token"`
	PlayerID     string `json:"player_id"`
	HasCharacter bool   `json:"has_character"`
	Nickname     string `json:"nickname"`
}

type envelope struct {
	Cmd  int32           `json:"cmd"`
	Seq  int32           `json:"seq"`
	Code int32           `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

func main() {
	base := "http://127.0.0.1:8890"
	user := fmt.Sprintf("t%d", time.Now().Unix())
	body, _ := json.Marshal(map[string]string{"username": user, "password": "123"})
	resp, err := http.Post(base+"/api/v1/login", "application/json", bytes.NewReader(body))
	if err != nil {
		fatal(err)
	}
	var lr apiResp
	decode(resp.Body, &lr)
	if lr.Code != 0 {
		fatal(fmt.Errorf("login: %s", lr.Msg))
	}
	var ld loginData
	_ = json.Unmarshal(lr.Data, &ld)
	if !ld.HasCharacter {
		req, _ := http.NewRequest("POST", base+"/api/v1/character", bytes.NewReader(mustJSON(map[string]string{
			"nickname": "测试", "avatar": "avatar1",
		})))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+ld.Token)
		resp2, err := http.DefaultClient.Do(req)
		if err != nil {
			fatal(err)
		}
		var cr apiResp
		decode(resp2.Body, &cr)
		if cr.Code != 0 {
			fatal(fmt.Errorf("character: %s", cr.Msg))
		}
	}

	wsURL := "ws://127.0.0.1:8890/ws?token=" + ld.Token
	ws, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		fatal(err)
	}
	defer ws.Close()

	seq := int32(1)
	send := func(cmd int32, data any) {
		raw, _ := json.Marshal(data)
		_ = ws.WriteJSON(envelope{Cmd: cmd, Seq: seq, Data: raw})
		seq++
	}

	errCh := make(chan error, 1)
	done := make(chan struct{})
	go func() {
		for {
			var env envelope
			if err := ws.ReadJSON(&env); err != nil {
				return
			}
			fmt.Printf("recv cmd=%d code=%d msg=%s data=%s\n", env.Cmd, env.Code, env.Msg, string(env.Data))
			if env.Code != 0 {
				errCh <- fmt.Errorf("cmd %d: %s", env.Cmd, env.Msg)
				return
			}
			if env.Cmd == 20206 || env.Cmd == 20208 {
				close(done)
				return
			}
		}
	}()

	send(20101, map[string]any{})
	fmt.Println("matching, waiting up to 25s for bots...")
	select {
	case err := <-errCh:
		fatal(err)
	case <-done:
		fmt.Println("OK: game started")
	case <-time.After(25 * time.Second):
		fatal(fmt.Errorf("timeout waiting for game start"))
	}
}

func decode(r io.Reader, v any) {
	defer func() { _ = (r.(io.Closer)).Close() }()
	_ = json.NewDecoder(r).Decode(v)
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "FAIL:", err)
	os.Exit(1)
}
