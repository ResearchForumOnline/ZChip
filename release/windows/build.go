// Run from the repository root with go run ./release/windows/build.go -out dist.
// Only the Go standard library is required, including on non-Windows hosts.
package main

import (
	"bytes"
	"crypto/sha256"
	"debug/pe"
	"embed"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"image/png"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
)

//go:embed icons/*.png
var icons embed.FS

var le = binary.LittleEndian

// Resource records are little-endian, with UTF-16 keys and DWORD padding.
func packed(values ...any) []byte {
	var buf bytes.Buffer
	for _, v := range values {
		if err := binary.Write(&buf, le, v); err != nil {
			panic(err) // All callers use fixed-size numeric fields.
		}
	}
	return buf.Bytes()
}

func padded(b []byte) []byte {
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

func wide(s string) []byte { return packed(utf16.Encode([]rune(s + "\x00"))) }

// VS_VERSIONINFO and its children share a header. String lengths are measured
// in UTF-16 code units, while the fixed file info and translation use bytes.
func block(key string, text bool, value []byte, children ...[]byte) []byte {
	kind, size := uint16(0), uint16(len(value))
	if text {
		kind, size = 1, size/2
	}
	data := append(padded(packed([3]uint16{0, size, kind}, wide(key))), value...)
	for _, child := range children {
		data = append(padded(data), child...)
	}
	le.PutUint16(data, uint16(len(data)))
	return data
}

func versionInfo(product, filename, version string) ([]byte, error) {
	var words [3]uint32
	for i, part := range strings.Split(version, ".") {
		n, err := strconv.ParseUint(part, 10, 16)
		if err != nil {
			return nil, err
		}
		words[i] = uint32(n)
	}
	hi, lo := words[0]<<16|words[1], words[2]<<16
	// VS_FIXEDFILEINFO, Windows NT 32-bit API, application file type.
	fixed := packed([13]uint32{0xFEEF04BD, 0x10000, hi, lo, hi, lo, 0x3f, 0, 0x40004, 1})
	var stringsTable [][]byte
	for _, entry := range [][2]string{
		{"CompanyName", "Shafaet Brady Hussain"},
		{"FileDescription", product},
		{"FileVersion", version},
		{"InternalName", strings.TrimSuffix(filename, ".exe")},
		{"LegalCopyright", "Copyright (c) 2026 Shafaet Brady Hussain. All rights reserved under this licence."},
		{"OriginalFilename", filename},
		{"ProductName", product},
		{"ProductVersion", version},
	} {
		stringsTable = append(stringsTable, block(entry[0], true, wide(entry[1])))
	}
	return block("VS_VERSION_INFO", false, fixed,
		block("StringFileInfo", true, nil, block("040904B0", true, nil, stringsTable...)),
		block("VarFileInfo", true, nil, block("Translation", false, packed([2]uint16{0x0409, 1200})))), nil
}

// Generate one COFF .rsrc section. Go's internal linker applies the ADDR32NB
// relocations to the data entries, so no C compiler or resource SDK is needed.
// https://learn.microsoft.com/windows/win32/debug/pe-format#the-rsrc-section
func resources(version []byte, arch string) ([]byte, error) {
	sizes := []int{24, 32, 48, 256}
	group := packed([3]uint16{0, 1, uint16(len(sizes))})
	var frames [][]byte
	for i, n := range sizes {
		frame, err := icons.ReadFile(fmt.Sprintf("icons/%d.png", n))
		if err != nil {
			return nil, err
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(frame))
		if err != nil || cfg.Width != n || cfg.Height != n || frame[24] != 8 || frame[25] != 2 {
			return nil, fmt.Errorf("expected %dx%d RGB PNG", n, n)
		}
		// In a group icon directory the byte value 0 represents 256 pixels.
		group = append(group, packed([4]byte{byte(n), byte(n)}, [2]uint16{1, 24}, uint32(len(frame)), uint16(i+1))...)
		frames = append(frames, frame)
	}
	// Resource directory levels are type, numeric ID and US English language.
	groups := []struct {
		id    uint32
		items [][]byte
	}{{3, frames}, {14, [][]byte{group}}, {16, [][]byte{version}}}
	var section []byte
	directory := func(count int) int {
		base := len(section)
		section = append(section, make([]byte, 16+count*8)...)
		le.PutUint16(section[base+14:], uint16(count))
		return base
	}
	entry := func(base, index int, id, offset uint32) {
		slot := section[base+16+index*8:]
		le.PutUint32(slot, id)
		le.PutUint32(slot[4:], offset)
	}
	type leaf struct {
		language int
		data     []byte
	}
	root := directory(len(groups))
	var leaves []leaf
	const subdir = 1 << 31
	for i, g := range groups {
		types := directory(len(g.items))
		entry(root, i, g.id, uint32(types)|subdir)
		for j, blob := range g.items {
			lang := directory(1)
			entry(types, j, uint32(j+1), uint32(lang)|subdir)
			leaves = append(leaves, leaf{lang, blob})
		}
	}
	machine, relocation := uint16(pe.IMAGE_FILE_MACHINE_AMD64), uint16(3)
	if arch == "arm64" {
		machine, relocation = pe.IMAGE_FILE_MACHINE_ARM64, 2
	}
	var relocs []pe.Reloc
	dataStart := len(section) + 16*len(leaves)
	var data []byte
	for _, item := range leaves {
		offset := uint32(len(section))
		entry(item.language, 0, 0x0409, offset)
		relocs = append(relocs, pe.Reloc{VirtualAddress: offset, Type: relocation})
		section = append(section, packed([4]uint32{uint32(dataStart + len(data)), uint32(len(item.data))})...)
		data = padded(append(data, item.data...))
	}
	section = append(section, data...)
	name := [8]byte{'.', 'r', 's', 'r', 'c'}
	raw := uint32(binary.Size(pe.FileHeader{}) + binary.Size(pe.SectionHeader32{}))
	sh := pe.SectionHeader32{Name: name, SizeOfRawData: uint32(len(section)), PointerToRawData: raw,
		PointerToRelocations: raw + uint32(len(section)), NumberOfRelocations: uint16(len(relocs)),
		Characteristics: pe.IMAGE_SCN_CNT_INITIALIZED_DATA | pe.IMAGE_SCN_MEM_READ}
	head := pe.FileHeader{Machine: machine, NumberOfSections: 1, NumberOfSymbols: 1,
		PointerToSymbolTable: sh.PointerToRelocations + uint32(binary.Size(relocs))}
	sym := pe.COFFSymbol{Name: name, SectionNumber: 1, StorageClass: 3}
	return packed(head, sh, section, relocs, sym, uint32(4)), nil
}

var appVersion = regexp.MustCompile(`(?m)^const (?:AppVersion|ServerVersion) = "([0-9]+\.[0-9]+\.[0-9]+)"`)

func build(edition, arch, out string) error {
	product := "ZChip " + strings.ToUpper(edition[:1]) + edition[1:]
	module := "zchip-" + edition
	filename := module + "-windows-" + arch + ".exe"
	dest := filepath.Join(out, filename)
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		return fmt.Errorf("choose an unused output path for %s", dest)
	}
	// Keep the checkout free of generated .syso files, even between builds.
	stage, err := os.MkdirTemp(out, ".zchip-build-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	goCmd := func(dir string, args ...string) *exec.Cmd {
		cmd := exec.Command("go", args...)
		cmd.Dir, cmd.Stderr = dir, os.Stderr
		cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH="+arch, "CGO_ENABLED=0", "GOWORK=off")
		return cmd
	}
	list, err := goCmd(module, "list", "-json", ".").Output()
	if err != nil {
		return err
	}
	var pkg struct{ GoFiles, EmbedFiles []string }
	if err := json.Unmarshal(list, &pkg); err != nil {
		return err
	}
	var version string
	files := append([]string{"go.mod"}, pkg.GoFiles...)
	for _, file := range append(files, pkg.EmbedFiles...) {
		if !filepath.IsLocal(file) {
			return fmt.Errorf("invalid module path %q", file)
		}
		data, err := os.ReadFile(filepath.Join(module, file))
		if err != nil {
			return err
		}
		if strings.HasSuffix(file, ".go") {
			if match := appVersion.FindSubmatch(data); match != nil {
				version = string(match[1])
			}
		}
		path := filepath.Join(stage, file)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(path, data, 0644); err != nil {
			return err
		}
	}
	if version == "" {
		return fmt.Errorf("no three-part AppVersion or ServerVersion constant in %s", module)
	}
	info, err := versionInfo(product, filename, version)
	if err != nil {
		return err
	}
	obj, err := resources(info, arch)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(stage, "brand_windows_"+arch+".syso"), obj, 0644); err != nil {
		return err
	}
	exe := filepath.Join(stage, filename)
	if err := goCmd(stage, "build", "-trimpath", "-buildvcs=false", "-ldflags=-s -w -buildid=", "-o", exe, ".").Run(); err != nil {
		return err
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	if err := os.Rename(exe, dest); err != nil {
		return err
	}
	fmt.Printf("%x  %s\n", sha256.Sum256(data), filename)
	return nil
}

func main() {
	log.SetFlags(0)
	out := flag.String("out", "dist", "Windows release output directory")
	arch := flag.String("arch", "amd64", "amd64 or arm64")
	edition := flag.String("edition", "all", "auto, server, code or all")
	flag.Parse()
	if flag.NArg() != 0 || (*arch != "amd64" && *arch != "arm64") {
		log.Fatal("expected -arch amd64 or -arch arm64 and no positional arguments")
	}
	dir, err := filepath.Abs(*out)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		log.Fatal(err)
	}
	matched := false
	for _, name := range []string{"auto", "server", "code"} {
		if *edition == "all" || *edition == name {
			matched = true
			if err := build(name, *arch, dir); err != nil {
				log.Fatal(err)
			}
		}
	}
	if !matched {
		log.Fatal("expected -edition auto, server, code or all")
	}
}
