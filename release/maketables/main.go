// Build the actual Auto and Server lookup tables from ZMath Code.
// Run from the repository root. Without -write, check the tracked outputs.
package main

import (
	"bytes"
	"crypto/sha256"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
)

const count = 1 << 14

func generate(bin, name string) [][]byte {
	src := filepath.Join("zmath", name)
	audit := exec.Command(bin, "run", src)
	audit.Stdout, audit.Stderr = os.Stdout, os.Stderr
	if err := audit.Run(); err != nil {
		log.Fatal(err)
	}
	cmd := exec.Command(bin, "call", src, "emit")
	cmd.Stderr = os.Stderr
	result, err := cmd.Output()
	if err != nil {
		log.Fatal(err)
	}
	fields := bytes.Fields(result)
	if len(fields) != count {
		log.Fatalf("%s: expected %d states, got %d", name, count, len(fields))
	}
	return fields
}

func verify(path string, table []byte, write bool) {
	if write {
		if err := os.WriteFile(path, table, 0644); err != nil {
			log.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, table) {
		log.Fatalf("%s does not match ZMath output", path)
	}
	fmt.Printf("%x  %s\n", sha256.Sum256(table), path)
}

func main() {
	bin := flag.String("zmath", "zmath", "ZMath Code executable")
	write := flag.Bool("write", false, "regenerate scrubber and Mind tables")
	flag.Parse()
	fields := generate(*bin, "codebooks.zm")
	table := make([]byte, count*2)
	var tally [2][256]int
	for w, f := range fields {
		val, err := strconv.ParseUint(string(f), 10, 16)
		if err != nil {
			log.Fatal(err)
		}
		for cb := 0; cb < 2; cb++ {
			state := byte(val >> (8 * cb))
			if state > 32 && state != 255 {
				log.Fatal("unexpected state")
			}
			tally[cb][state]++
			table[cb*count+w] = state
		}
	}
	for _, t := range tally {
		if t[0] != 32 || t[255] != 12992 {
			log.Fatal("wrong codebook population")
		}
		for _, n := range t[1:33] {
			if n != 105 {
				log.Fatal("wrong recovery neighbourhood")
			}
		}
	}
	mind := make([]byte, count)
	var clean [32]int
	for w, field := range generate(*bin, "mind.zm") {
		v, err := strconv.ParseUint(string(field), 10, 8)
		if err != nil {
			log.Fatal(err)
		}
		tag := byte(v)
		switch state := table[w]; {
		case state == 0 && tag < 32:
			clean[tag]++
		case state == 255 && tag == 255:
		case state >= 1 && state <= 32 && tag == 32+(state-1):
		default:
			log.Fatalf("Mind and V14 scrubber disagree at word %d", w)
		}
		mind[w] = tag
	}
	for _, hits := range clean {
		if hits != 1 {
			log.Fatal("each Mind payload must have one clean word")
		}
	}
	for _, app := range []string{"zchip-auto", "zchip-server"} {
		verify(filepath.Join(app, "codebooks.lut"), table, *write)
	}
	verify(filepath.Join("zchip-code", "mind14", "mind.lut"), mind, *write)
}
