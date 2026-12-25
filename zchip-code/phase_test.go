package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"
)

func TestPhasePlans(t *testing.T) {
	for _, budget := range []int{2, 3, 128, 1024, 8192, 1000000000} {
		var out bytes.Buffer
		if err := runPhase([]string{"--shots", fmt.Sprint(budget)}, &out); err != nil {
			t.Fatal(err)
		}
		var s phaseSweep
		if err := json.Unmarshal(out.Bytes(), &s); err != nil || len(s.Plans) != 64 {
			t.Fatalf("bad sweep %v", err)
		}
		for i, p := range s.Plans {
			if p.Payload != i/2 || p.Axis != []string{"X", "Z"}[i%2] {
				t.Fatal("plan order")
			}
			for _, terms := range [][]phaseTerm{p.Nearest, p.Bracket} {
				n := 0
				for _, v := range terms {
					if v.Shots < 1 || v.Weight <= 0 || !strings.Contains(v.ZQ, "probs") {
						t.Fatal("invalid term")
					}
					n += v.Shots
				}
				if n != budget {
					t.Fatal("budget mismatch")
				}
			}
			if math.IsNaN(p.BracketMSE) || p.NearestMSE < 0 || p.BracketMSE < 0 || (p.Recommendation == "bracket") != (p.BracketMSE < p.NearestMSE) {
				t.Fatal("recommendation")
			}
			if len(p.Nearest) != 1 || len(p.Bracket) != 2 || p.Bracket[0].Tick+1 != p.Bracket[1].Tick {
				t.Fatal("settings")
			}
			v, err := p.estimate("bracket", fmt.Sprintf("%d,%d", p.Bracket[0].Shots, p.Bracket[1].Shots))
			if err != nil || v <= 1 {
				t.Fatal("must preserve out of range estimates", v, err)
			}
		}
	}
}
func TestPhaseInput(t *testing.T) {
	var out bytes.Buffer
	for _, arg := range []string{"--shots 1", "--shots 1000000001", "--axis Y", "--payload 32", "--method bracket", "--zeros 5", "--payload 0 --axis X --method nearest --zeros -1", "--payload 0 --axis Z --method bracket --zeros 0,100000", "--payload 1 --axis X --method nearest --zeros 1,2"} {
		if runPhase(strings.Fields(arg), &out) == nil {
			t.Fatalf("accepted %s", arg)
		}
	}
	out.Reset()
	if e := runPhase(strings.Fields("--payload 8 --axis X --method nearest --shots 100 --zeros 75"), &out); e != nil || !strings.Contains(out.String(), `"estimate": 0.5`) {
		t.Fatal(e, out.String())
	}
}
