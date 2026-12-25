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

func main() {
	bin := flag.String("zmath", "zmath", "ZMath Code 0.1.8 executable")
	write := flag.Bool("write", false, "regenerate both product tables")
	flag.Parse()
	src := filepath.Join("zmath", "codebooks.zm")
	audit := exec.Command(*bin, "run", src)
	audit.Stdout, audit.Stderr = os.Stdout, os.Stderr
	if err := audit.Run(); err != nil {
		log.Fatal(err)
	}
	cmd := exec.Command(*bin, "call", src, "emit")
	cmd.Stderr = os.Stderr
	result, err := cmd.Output()
	if err != nil {
		log.Fatal(err)
	}
	fields := bytes.Fields(result)
	const count = 1 << 14
	if len(fields) != count {
		log.Fatalf("expected %d pairs of states, got %d", count, len(fields))
	}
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
	for _, app := range []string{"zchip-auto", "zchip-server"} {
		path := filepath.Join(app, "codebooks.lut")
		if *write {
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
}
