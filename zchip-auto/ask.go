package main

// A read-only topic retriever built from ZChip Mind's learned token embeddings.
// No generation. Its only possible outputs are the named topics and abstention.
import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"
)

//go:embed ask-topics.txt
var mindExamples string

const mindWidth = 256

type mindVec [mindWidth]float32

// Each position in a group holds the same component of up to four
// anchors. The guide builds these read-only rows once per topic.
type mindTile [mindWidth][4]float32

type mindTopic struct {
	name  string
	tiles []mindTile
	count int
}

type mindGuide struct {
	words   map[string]mindVec
	topics  []mindTopic
	cues    map[string]map[string]bool
	anchors map[string]*anchorScore
}

// Slots exist only for phrases in the bundled topic index. An exact
// normalized phrase always scores the same against this immutable guide.
// No user strings, live readings or answer text are retained.
type anchorScore struct {
	once  sync.Once
	match guideMatch
}

type guideMatch struct {
	Topic      string
	similarity float64
	margin     float64
}

func (v *mindVec) normalize() bool {
	var n float64
	for _, x := range v {
		n += float64(x) * float64(x)
	}
	if !(n > 1e-14) || math.IsInf(n, 0) {
		return false
	}
	norm := float32(1 / math.Sqrt(n))
	for i := range v {
		v[i] *= norm
	}
	return true
}
func (v *mindVec) plus(x *mindVec) {
	for i := range v {
		v[i] += x[i]
	}
}

// Four independent float64 sums preserve the original component order.
func (tile *mindTile) dots(v *mindVec) [4]float64 {
	var a, b, c, d float64
	for i, x := range v {
		y := float64(x)
		w := &tile[i]
		a += y * float64(w[0])
		b += y * float64(w[1])
		c += y * float64(w[2])
		d += y * float64(w[3])
	}
	return [4]float64{a, b, c, d}
}

func (topic *mindTopic) best(v *mindVec, top float64) float64 {
	for i := range topic.tiles {
		scores := topic.tiles[i].dots(v)
		for lane := 0; lane < min(4, topic.count-4*i); lane++ {
			if scores[lane] > top {
				top = scores[lane]
			}
		}
	}
	return top
}

// The format-1 tokenizer reserves IDs 0 and 1. Each subsequent
// vocabulary row is one byte or an ordered merge of two earlier rows.
func mindBPE(s string, merges map[[2]int]int) []int {
	ids := make([]int, len(s))
	for i := range ids {
		ids[i] = int(s[i]) + 2
	}
	for len(ids) > 1 {
		best, pos := 1600, -1
		for i := 1; i < len(ids); i++ {
			if id, ok := merges[[2]int{ids[i-1], ids[i]}]; ok && id < best {
				best, pos = id, i
			}
		}
		if pos < 0 {
			break
		}
		ids[pos-1] = best
		ids = append(ids[:pos], ids[pos+1:]...)
	}
	return ids
}

// Neutral wording can be discarded. Unknown content words instead force abstention.
var mindFiller = mindWordSet(`a able about actually affect after again ago all alone along already always am an any
anything anywhere app application are as at available away be been before behind being
between built by called can case clear come compare comparison computer contents could
cover current currently describe did difference do does down during each either entries
ever every everything explain far find fine first five for from fully get gets given giving
going got had happen happened happening has have help here how i if in into is it its
itself just keep kind know last latest little make makes many marked me mean means more
most much my need now of often ok okay only our out outside phrase please possible prior
program quick reading real really recently required right s same say second see should show
since so some somewhere specific starting still such supposed take tell than that the then
there these they think this those though through to today too under understand up us use
using want was we went were what when where whether which while who why will with within
without work working would you your zchip`)
var mindCommands = mindWordSet(`delete update change install uninstall run turn enable disable stop generate
pause resume erase clear reset open create write download upload build fix use repair recover restore start make remove set restart`)

const mindExtras = `ac flag embedded triggered trigger diagnostics finish laptop assistant generation info questions switch
CPU GPU access active activity advertised age answer assistant automatic back bad baseline
battery beat benchmark better busy card charts check claims cloud communication complete
completed connection contact contain copy correct count damage dashboard data date day
details different done drive error exactly expected external extra fact fail failed failing
fast file finished folder go hard hardware high history home immediate information initial
input internet job laptop leave link load local location log logged logs long lose lost
machine made matter measurement memory message missing model monitor network normal number
operating order original overall paid part pass passed pc performance personal phone plug
power previous problem prompt protected protection public quality read reason receive
recent recover reference repair report request research response result run safe safely
save scan score separate share sleep slow spare speed state status stay step stop stored
system table talk test time took total track unknown upload usable usage used users valid
validator value values verification verified verify via wait wake win word wrong`

func mindWordSet(list string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(list) {
		out[w] = true
	}
	return out
}

// Avoid treating compound requests as questions about whichever subject
// happens to receive the higher similarity score.
var mindSubjects = func() map[string]int {
	out := map[string]int{}
	for i, group := range []string{
		"pause battery idle switch",
		"integrity V14 vault rejection error detect word",
		"repair recover restore backup",
		"benchmark baseline median",
		"research certificate lab published",
		"route router calibration",
		"privacy upload telemetry private track phone share",
		"assistant chatbot mind chat",
	} {
		for _, word := range strings.Fields(group) {
			out[word] = i + 1
		}
	}
	return out
}()

var mindAliases = func() map[string]string {
	out := map[string]string{}
	for _, group := range strings.Split(`AI ai
CPU cpu
GPU gpu gpus
V14 v14
accelerate accelerated acceleration
activity activities
agent agents
answer answers replies reply
applied apply applies
assistant helper helpers
backup backups
bar bars
benchmark benchmarks benchmarking
bit bits
calibration calibrated calibrate calibrating
certificate certificates certified certification
changed change changes
check checked checks checking
chosen chose choose chooses picked pick
collect collects collected collection
connection connections connect
copy copies
count counts
completed finished finish complete
stored stores store
passed pass passes
flag flagged flags
power powers
damage damaged
decisions decision decide decides decided
detect detected detecting detects
disable disabled
enable enabled
error errors corruption corrupted corrupt
fail fails failure failures
fast quick quicker quickest
fault faults
fell fall falls
file files
fix fixed
flip flipped flips
generated generate generates
healed heal heals healing
job task tasks jobs
kernel kernels
leave leaves
load loaded
machine machines
report reports
measurement measure measured measurements measuring
normal ordinary
number numbers
operation operations
original originals
parameter parameters
pause pauses paused pausing
performance perform performs
prompt prompts
question questions
recover recovered recovery recovering recoveries
rejection reject rejected rejects
repair repairs repaired repairing mend
research studies study researchers paper findings finding
restore restored restores restoring restoration
result results
route routed routes routing
rule rules
run running runs
save saved
scan scanned scans scanning
send sends sent sending
server servers
share shared sharing
size big large
speed speedup speedups
stop stopped
switch switched switches
test tests tested testing
time times timing timings timed durations duration
track tracks tracked tracking
upload uploaded uploads uploading
used uses
weight weights
win wins won winning
word words
wrong incorrect`, "\n") {
		ws := strings.Fields(group)
		for _, w := range ws {
			out[strings.ToLower(w)] = ws[0]
		}
	}
	return out
}()

func mindTokens(raw string) []string {
	if len(raw) == 0 || len(raw) > 180 {
		return nil
	}
	s := strings.ToLower(strings.ReplaceAll(raw, "’", "'"))
	s = strings.ReplaceAll(s, "'s", "")
	s = strings.ReplaceAll(s, "before and after", "benchmark")
	for _, c := range s {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && !strings.ContainsRune(" ?'.,!-", c) {
			return nil
		}
	}
	words := strings.FieldsFunc(s, func(c rune) bool { return (c < 'a' || c > 'z') && (c < '0' || c > '9') })
	if len(words) > 22 || strings.Count(s, "?") > 1 {
		return nil
	}
	var out []string
	var started bool
	var subject int
	for _, word := range words {
		if !started && !strings.Contains(" please could would you can just zchip ", " "+word+" ") {
			started = true
			if mindCommands[word] && len(words) > 1 && !strings.HasPrefix(s, "repair log") && !strings.HasPrefix(s, "repair history") {
				return nil
			}
		}
		if word == "and" || word == "also" || word == "plus" {
			return nil
		}
		if word == "or" && (strings.Contains(s, "on or off") || strings.Contains(s, "off or on")) {
			continue
		}
		if mindFiller[word] {
			continue
		}
		if v, ok := mindAliases[word]; ok {
			word = v
		}
		if j := mindSubjects[word]; j > 0 {
			if subject != 0 && subject != j && !((j == 2 && subject == 3) || (j == 3 && subject == 2)) {
				return nil
			}
			subject = j
		}
		if len(out) == 0 || word != out[len(out)-1] {
			out = append(out, word)
		}
	}
	// Bare wall-clock requests do not ask about timing a local workload.
	if (len(out) == 1 && out[0] == "time" || len(out) == 2 && out[0] == "local" && out[1] == "time") && strings.HasSuffix(strings.Trim(s, " .!?"), " time") {
		return nil
	}
	if len(out) > 8 || (len(out) > 0 && out[0] == "go") {
		return nil
	}
	return out
}

func (g *mindGuide) pool(words []string) (v mindVec, ok bool) {
	for _, w := range words {
		x, known := g.words[w]
		if !known {
			return v, false
		}
		v.plus(&x)
	}
	ok = v.normalize()
	return v, ok
}

// Only use this with the authenticated built-in model, never an operator
// override. Decode the existing vocabulary once, not once per question.
func newMindGuide(m *MindModel) *mindGuide {
	if m == nil || m.Status.Mode != ModeModel || m.Status.Valid != 5623808 || m.Status.Tensors != 77 || m.Status.Rejected != 0 || m.Status.Recovered != 0 || m.Status.Values != 5623808 {
		return nil
	}
	var tok struct {
		Merges [][2]int `json:"merges"`
		Size   int      `json:"vocab_size"`
	}
	raw, err := json.Marshal(m.Header.Tokenizer)
	if err != nil || json.Unmarshal(raw, &tok) != nil || tok.Size != 1600 || len(tok.Merges) != 1342 {
		return nil
	}
	embeddings := m.Values["tok.weight"]
	if len(embeddings) != 1600*mindWidth {
		return nil
	}
	ranks := make(map[[2]int]int, len(tok.Merges))
	for i, p := range tok.Merges {
		n := 258 + i
		if p[0] < 2 || p[1] < 2 || p[0] >= n || p[1] >= n || ranks[p] != 0 {
			return nil
		}
		ranks[p] = n
	}
	slots := make([]anchorScore, strings.Count(mindExamples, "|"))
	g := &mindGuide{
		words:   map[string]mindVec{},
		cues:    map[string]map[string]bool{},
		anchors: make(map[string]*anchorScore, len(slots)),
	}
	addTokens := func(ws []string) bool {
		for _, w := range ws {
			if _, ok := g.words[w]; ok {
				continue
			}
			var v mindVec
			for _, id := range mindBPE(w, ranks) {
				var x mindVec
				copy(x[:], embeddings[id*mindWidth:(id+1)*mindWidth])
				if !x.normalize() {
					return false
				}
				v.plus(&x)
			}
			if !v.normalize() {
				return false
			}
			g.words[w] = v
		}
		return true
	}
	if !addTokens(strings.Fields(mindExtras)) {
		return nil
	}
	for _, line := range strings.Split(strings.TrimSpace(mindExamples), "\n") {
		parts := strings.Split(strings.TrimSpace(line), "|")
		g.cues[parts[0]] = map[string]bool{}
		topic := mindTopic{name: parts[0], tiles: make([]mindTile, (len(parts)+2)/4)}
		seen := map[string]bool{}
		for _, p := range parts[1:] {
			ws := mindTokens(p)
			if len(ws) == 0 {
				continue
			}
			key := strings.Join(ws, " ")
			if seen[key] {
				continue
			}
			seen[key] = true
			if g.anchors[key] == nil {
				g.anchors[key] = &slots[len(g.anchors)]
			}
			for _, w := range ws {
				g.cues[parts[0]][w] = true
			}
			if !addTokens(ws) {
				return nil
			}
			vec, ok := g.pool(ws)
			if !ok {
				return nil
			}
			tile := &topic.tiles[topic.count/4]
			// A precomputed one-qubit simulation assigns a unique bank to
			// each arm. Nothing is simulated or permuted during a query.
			lane := mindSpiral[(topic.count/4)%len(mindSpiral)][topic.count%4]
			for i, x := range vec {
				tile[i][lane] = x
			}
			topic.count++
		}
		topic.tiles = topic.tiles[:(topic.count+3)/4]
		if tail := topic.count % 4; tail != 0 {
			// Pack a final partial ring into the low banks. Copy each
			// complete row before overwriting any of its four entries.
			last := len(topic.tiles) - 1
			bank := mindSpiral[last%len(mindSpiral)]
			tile := &topic.tiles[last]
			for i, row := range tile {
				tile[i] = [4]float32{}
				for j := 0; j < tail; j++ {
					tile[i][j] = row[bank[j]]
				}
			}
		}
		g.topics = append(g.topics, topic)
	}
	return g
}

// Return an empty topic on low similarity, uncertain margin or unknown words.
// Scores are cosine similarities, not probabilities.
func mindQuestion(q string) []string {
	ws := mindTokens(q)
	if len(ws) == 0 {
		return nil
	}
	if len(ws) == 1 && strings.Contains(" name activity measurement machine hardware data log mode details work result file ", " "+ws[0]+" ") {
		return nil
	}
	if strings.Contains(" "+strings.ToLower(q)+" ", " switch ") && len(ws) > 1 && (ws[1] == "off" || ws[1] == "on") {
		return nil
	}
	return ws
}

func (g *mindGuide) classify(q string) guideMatch {
	if g == nil {
		return guideMatch{}
	}
	ws := mindQuestion(q)
	if len(ws) == 0 {
		return guideMatch{}
	}
	if slot := g.anchors[strings.Join(ws, " ")]; slot != nil {
		// A phrase may occur in more than one topic. Score the whole
		// index on its first use so ties and abstentions remain exact.
		slot.once.Do(func() { slot.match = g.score(ws) })
		return slot.match
	}
	return g.score(ws)
}

func (g *mindGuide) score(ws []string) guideMatch {
	v, ok := g.pool(ws)
	if !ok {
		return guideMatch{}
	}
	byTopic := map[string]float64{}
	for i := range g.topics {
		topic := &g.topics[i]
		if best := topic.best(&v, byTopic[topic.name]); best > 0 {
			byTopic[topic.name] = best
		}
	}
	return g.pickTopic(ws, byTopic)
}

// A minimum similarity, separation from the runner-up and a shared
// content word are all required. The thresholds are conservative heuristics.
func (g *mindGuide) pickTopic(ws []string, byTopic map[string]float64) guideMatch {
	var top, second float64
	var topic string
	for key, d := range byTopic {
		if d > top {
			second, top, topic = top, d, key
		} else if d > second {
			second = d
		}
	}
	overlap := false
	for _, w := range ws {
		if g.cues[topic][w] {
			overlap = true
		}
	}
	if !overlap || top < .64 || top-second < .095 {
		return guideMatch{similarity: top, margin: top - second}
	}
	return guideMatch{topic, top, top - second}
}

// AskAnswer is a single, read-only explanation. The topic is chosen from a
// closed set. The text and every figure come from code and the live snapshot.
type AskAnswer struct {
	Topic  string `json:"topic"`
	Mode   string `json:"mode"`
	Answer string `json:"answer"`
}

func (s *Service) ask(question string) AskAnswer {
	if reason := unsupportedScope(question); reason != "" {
		return AskAnswer{"unknown", "abstain", reason}
	}
	key, requested := requestedCounter(question)
	if requested && key == "" {
		return AskAnswer{"unknown", "abstain", "I can’t identify one verified count. Open Exact counts or type a label such as “Words recovered”."}
	}
	snap := s.readStatus(false)
	if requested {
		if a, ok := guideCounter(&snap, key); ok {
			return a
		}
		return AskAnswer{"unknown", "abstain", "That count is unavailable."}
	}
	if snap.ManagedMind && !snap.Off && !snap.Checking && snap.Problem == "" && snap.Agent.Mode == ModeModel && snap.Agent.Rejected == 0 && snap.Agent.Recovered == 0 {
		if match := s.guide.classify(question); match.Topic != "" {
			return explainSnapshot(snap, match.Topic, "mind")
		}
	}
	// When the classifier is unavailable or uncertain, only a direct,
	// unambiguous topic name can select a rule. Never match a substring.
	return explainSnapshot(snap, explicitTopic(question), "rules")
}

func (s *Service) explainTopic(topic string) AskAnswer {
	snap := s.readStatus(false)
	if a, ok := guideCounter(&snap, topic); ok {
		return a
	}
	return explainSnapshot(snap, explicitTopic(topic), "rules")
}

func explicitTopic(q string) string {
	if len(q) > 180 {
		return ""
	}
	switch strings.ToLower(strings.Trim(strings.TrimSpace(q), "?.!")) {
	case "status", "switch", "power", "battery", "is zchip running", "is zchip on":
		return "status"
	case "integrity", "v14", "vault", "checks", "v14 integrity", "integrity check":
		return "integrity"
	case "repair", "repairs", "repair log", "recovery", "backups":
		return "repair"
	case "bench", "benchmark", "benchmarks", "speed", "local benchmarks", "performance":
		return "bench"
	case "research", "certificates", "research certificates":
		return "research"
	case "routing", "routes", "routing decisions", "calibration":
		return "routing"
	case "privacy", "telemetry", "offline":
		return "privacy"
	case "mind", "assistant", "zchip mind", "model", "assistant weights":
		return "mind"
	}
	return ""
}

func countPhrase(n int64, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
func explainSnapshot(s StatusSnapshot, topic, mode string) AskAnswer {
	var message string
	switch topic {
	case "status":
		switch {
		case s.SwitchWarning != "":
			message = "ZChip could not read the saved switch. Routing and background work are paused until you save a new choice."
		case s.Off:
			message = "ZChip is off. New checks, benchmarks and routing are paused. The vault remains readable."
		case s.Pause == string(PauseBattery):
			message = "ZChip is on. Background checks are paused on battery power."
		case s.Pause == string(PauseUnknown):
			message = "ZChip is waiting for a CPU reading before resuming background checks."
		case s.Pause == string(PauseLoad):
			message = fmt.Sprintf("ZChip is on. Background checks resume after two CPU readings at or below 70%%. The latest reading was %d%%.", s.LoadPct)
		default:
			message = "ZChip is on and background checks are enabled."
		}
		if s.Measuring {
			message += " A benchmark is in progress."
		}
		if s.Checking {
			message += " An integrity check is in progress."
		}
	case "integrity":
		switch {
		case s.Problem != "":
			message = "The latest check reported a problem. Review V14 integrity before relying on these weights."
		case s.Checking:
			message = "ZChip is checking the weights now."
		case s.Checked == "":
			message = "No successful check has been recorded."
		default:
			message = "ZChip has checked the assistant weights."
		}
		message += fmt.Sprintf(" This session recorded %s, %s and %s. Totals include repeated checks.", countPhrase(s.Vault.Valid, "valid word", "valid words"), countPhrase(s.Vault.Detected, "detected error", "detected errors"), countPhrase(s.Vault.Rejected, "rejected word", "rejected words"))
	case "repair":
		message = fmt.Sprintf("ZChip recovered %s in memory this session. File restorations are tracked separately.", countPhrase(s.Vault.Recovered, "word", "words"))
		if len(s.Notes) == 0 {
			message += " The repair log is empty for this session."
		} else {
			// Avoid exposing local paths or arbitrary log text in the answer.
			switch last := s.Notes[len(s.Notes)-1].Text; {
			case strings.HasPrefix(last, "Restored the bundled weights"):
				message += " The latest repair restored the bundled weights and saved the previous file as a backup beside them."
			case strings.HasPrefix(last, "Saved the damaged calibration"):
				message += " The latest repair backed up a damaged calibration. Run benchmarks again for new local timings."
			default:
				message += " See the repair log for the latest event."
			}
		}
	case "bench":
		message = explainTiming(s)
	case "research":
		message = fmt.Sprintf("The monitor lists %s. Each describes a specific workload and test system. Open Research certificates for the hardware and timings. These results do not predict speed on this computer.", countPhrase(int64(s.Certificates), "valid research certificate", "valid research certificates"))
	case "routing":
		message = fmt.Sprintf("This session has %s and %s of the default path. Routing requires an exact workload and machine match, a valid certificate and a matching local win.", countPhrase(s.Routed, "routed decision", "routed decisions"), countPhrase(s.FellBack, "use", "uses"))
		if s.Off {
			message += " Routing is currently off."
		}
	case "privacy":
		message = "ZChip Auto serves this monitor on a loopback address on your computer. It processes these questions locally, without logging the question or sending it to an external service. Settings, benchmark results and activity logs are local files."
	case "mind":
		switch {
		case s.Problem != "" || s.Agent.Mode != ModeModel:
			message = "The verified assistant model is unavailable. You can still choose a named topic for a rule-based explanation."
		case mode == "mind":
			message = fmt.Sprintf("ZChip loaded %d model values. The guide uses its learned token embeddings to select one of eight topics. Fixed text and live readings supply the answer. It cannot run commands.", s.Agent.Values)
		default:
			message = fmt.Sprintf("ZChip loaded %d model values. This explanation uses a fixed rule. The guide only explains local status and cannot run commands.", s.Agent.Values)
		}
	default:
		return AskAnswer{"unknown", "abstain", "I couldn't identify one supported topic. Try status, integrity, repair, benchmarks, research, routing, privacy or Mind. I can't change settings."}
	}
	return AskAnswer{topic, mode, message}
}

func explainTiming(s StatusSnapshot) string {
	if s.Measuring {
		return "The benchmark is running. The monitor will show both sets of timings when it finishes."
	}
	if s.BenchError != "" {
		return "The latest benchmark failed. Check the monitor for details before comparing the results."
	}
	var measurements []string
	for _, r := range s.Results {
		var label string
		switch r.Workload {
		case "packed-clean":
			label = "Direct scan of clean words"
		case "packed-sparse":
			label = "Direct scan with sparse damage"
		case "vault-scrub":
			label = "V14 scan compared with a file hash"
		case "zdot":
			label = "Dot product compared with the plain calculation"
		default:
			continue
		}
		if !(r.ZChipMs > 0 && r.ControlMs > 0) || math.IsInf(r.ZChipMs, 0) || math.IsInf(r.ControlMs, 0) {
			continue
		}
		measurements = append(measurements, fmt.Sprintf("%s took %.4g ms for ZChip and %.4g ms for the baseline.", label, r.ZChipMs, r.ControlMs))
		if len(measurements) == 2 {
			break
		}
	}
	if len(measurements) == 0 {
		if s.Off {
			return "There are no local timings to compare. Turn ZChip on before starting a benchmark."
		}
		return "There are no local timings to compare. Choose Run benchmarks to measure this computer."
	}
	return strings.Join(measurements, " ") + " These are local medians. A shorter time is faster."
}
