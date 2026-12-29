package main

import (
	"math"
	"strings"
	"unicode"
)

// Session totals cannot answer per-file questions, comparisons, history or
// remote requests. Check scope before the topic classifier drops filler words.
// Do not infer the intended field from an ambiguous request for a number.
func unsupportedScope(question string) string {
	if len(question) == 0 || len(question) > 180 {
		return "Ask one short question about this monitor."
	}
	const local = "I can show readings for this session on this PC. I can’t look up individual files, rank results or inspect another device."
	q := strings.ToLower(strings.TrimSpace(question))
	if strings.ContainsAny(strings.TrimRight(q, ".!?"), "./\\:") {
		return local
	}
	for _, word := range strings.FieldsFunc(q, func(r rune) bool { return !unicode.IsLetter(r) }) {
		switch word {
		case "file", "files", "filename", "filenames", "folder", "folders", "directory",
			"document", "documents", "drive", "drives", "pathname", "paths",
			"rank", "ranks", "ranked", "ranking", "rankings", "top", "best", "worst",
			"highest", "lowest", "most", "least", "fastest", "slowest", "largest", "smallest",
			"remote", "server", "another", "other", "previous", "old", "yesterday",
			"earlier", "elsewhere", "machines", "computers", "devices", "laptops":
			return local
		}
	}
	return ""
}

// The monitor and CLI share the same closed set of labels. Use one live
// snapshot and retain the eight public topic names in the API response.
func guideCounter(s *StatusSnapshot, label string) (AskAnswer, bool) {
	if len(label) == 0 || len(label) > 180 {
		return AskAnswer{}, false
	}
	key := strings.ToLower(strings.TrimSpace(label))
	if strings.HasSuffix(key, "?") || strings.HasSuffix(key, ".") || strings.HasSuffix(key, "!") {
		key = key[:len(key)-1]
	}
	const unavailable = "I can’t verify that reading right now. Check the monitor’s status and try again."
	missing := AskAnswer{"unknown", "abstain", unavailable}
	ready := s.ManagedMind && !s.Off && s.SwitchWarning == "" && !s.Checking && s.Problem == ""
	answer := func(topic, message string) (AskAnswer, bool) {
		return AskAnswer{topic, "rules", message}, true
	}
	switch key {
	case "words checked", "valid words", "words damaged", "words recovered", "words rejected":
		v := s.Vault
		// Each checked word is either valid or damaged. Each damaged
		// word is counted as either recovered in memory or rejected.
		if !ready || s.Checked == "" || v.Files <= 0 || v.Valid < 0 || v.Detected < 0 ||
			v.Recovered < 0 || v.Rejected < 0 || v.Valid > math.MaxInt64-v.Detected ||
			v.Recovered > v.Detected || v.Rejected != v.Detected-v.Recovered {
			return missing, true
		}
		const scope = " this session. Repeat scans count again."
		switch key {
		case "words checked":
			return answer("integrity", "ZChip checked "+countPhrase(v.Valid+v.Detected, "word", "words")+scope)
		case "valid words":
			return answer("integrity", "ZChip recorded "+countPhrase(v.Valid, "valid word", "valid words")+scope)
		case "words damaged":
			return answer("integrity", "ZChip detected "+countPhrase(v.Detected, "damaged word", "damaged words")+scope)
		case "words recovered":
			return answer("repair", "ZChip recovered "+countPhrase(v.Recovered, "word", "words")+" in memory"+scope+" File restorations are separate.")
		case "words rejected":
			return answer("integrity", "ZChip rejected "+countPhrase(v.Rejected, "word", "words")+scope)
		}
	case "routing decisions":
		if ready && s.Routed >= 0 && s.FellBack >= 0 && s.Routed <= math.MaxInt64-s.FellBack {
			return answer("routing", "The monitor recorded "+countPhrase(s.Routed+s.FellBack, "routing decision", "routing decisions")+" this session, including uses of the default path.")
		}
	case "routed decisions":
		if ready && s.Routed >= 0 {
			return answer("routing", "The monitor recorded "+countPhrase(s.Routed, "routed decision", "routed decisions")+" this session.")
		}
	case "default path uses":
		if ready && s.FellBack >= 0 {
			return answer("routing", "ZChip used the default path "+countPhrase(s.FellBack, "time", "times")+" this session.")
		}
	case "valid certificates":
		if ready && s.CertWarning == "" && s.Certificates >= 0 {
			return answer("research", "The monitor lists "+countPhrase(int64(s.Certificates), "valid research certificate", "valid research certificates")+".")
		}
	case "model values":
		if ready && s.Agent.Mode == ModeModel && s.Agent.Rejected == 0 && s.Agent.Recovered == 0 &&
			s.Agent.Values > 0 && s.Agent.Valid == s.Agent.Values {
			return answer("mind", "The loaded assistant contains "+countPhrase(int64(s.Agent.Values), "model value", "model values")+".")
		}
	default:
		return AskAnswer{}, false
	}
	return missing, true
}
