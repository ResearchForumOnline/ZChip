//go:build windows && amd64

package archive

import (
	"encoding/json"
	"fmt"
)

type uiEvent struct {
	Event   string `json:"event"`
	Index   int    `json:"index"`
	Total   int    `json:"total"`
	Workers int    `json:"workers"`
	File    string `json:"file"`
	Output  string `json:"output"`
	Reason  string `json:"reason"`
	Signal  string `json:"signal"`
	Bytes   int64  `json:"bytes"`
}

func (s *uiEvent) send(event string) {
	if s == nil {
		return
	}
	s.Event = event
	msg, err := json.Marshal(s)
	if err == nil {
		fmt.Println("ZCHIP " + string(msg))
	}
}
func (s *uiEvent) mode(n int, w, why string) {
	if s == nil {
		return
	}
	s.Workers = n
	s.Signal = w
	s.Reason = why
	s.send("mode")
}
