package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Ask only the live monitor. A new process would have empty session counters.
func cmdAsk(args []string) int {
	text := strings.TrimSpace(strings.Join(args, " "))
	if len(text) == 0 || len(text) > 180 {
		fmt.Fprintln(os.Stderr, "usage: zchip-auto ask \"one short question\" (180 bytes maximum)")
		return 2
	}
	cfg, _, err := LoadConfig()
	if err != nil {
		fatal(err)
	}
	if !existingMonitor(cfg.StatusAddr) {
		fmt.Fprintln(os.Stderr, "Start ZChip Auto to ask about this session.")
		return 1
	}
	var a AskAnswer
	if !localQuery(cfg.StatusAddr, "ask", map[string]string{"question": text}, &a) || a.Answer == "" {
		fmt.Fprintln(os.Stderr, "No response from the local guide.")
		return 1
	}
	fmt.Printf("%s\n[%s • %s]\n", a.Answer, a.Topic, a.Mode)
	return 0
}

func localQuery(addr, endpoint string, input map[string]string, result any) bool {
	origin := "http://" + addr
	data, _ := json.Marshal(input)
	req, err := http.NewRequest(http.MethodPost, origin+"/api/"+endpoint, bytes.NewReader(data))
	if err != nil {
		fatal(err)
	}
	profile := currentProfile()
	if profile == "" {
		return false
	}
	req.Header.Set(profileHeader, profile)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", strings.TrimSuffix(origin, ":80"))
	client := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := client.Do(req)
	if err != nil {
		return false
	}
	defer r.Body.Close()
	return r.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(result) == nil
}
