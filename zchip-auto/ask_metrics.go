package main

import "strings"

// Parse count requests before topic matching. Only reporting words and
// explicit local scope may be removed. An unrecognized qualifier stays in
// the noun phrase and prevents a match. Never guess from a partial label.
func requestedCounter(question string) (string, bool) {
	if len(question) == 0 || len(question) > 180 {
		return "", true
	}
	q := strings.ToLower(strings.TrimSpace(question))
	if strings.HasSuffix(q, "?") || strings.HasSuffix(q, ".") || strings.HasSuffix(q, "!") {
		q = q[:len(q)-1]
	}
	q = strings.ReplaceAll(q, "’", "'")
	q = strings.ReplaceAll(q, ",", " ")
	raw := strings.Fields(q)
	asked := false
	for _, w := range raw {
		switch w {
		case "many", "count", "counts", "total", "totals", "tally", "number", "numbers", "often":
			asked = true
		}
	}
	if !asked {
		// Preserve broad questions about topics, including “certificates”.
		switch q {
		case "words checked", "words damaged", "words recovered", "words rejected", "valid words",
			"routed decisions", "routing decisions", "default path uses", "valid certificates", "model values":
			return q, true
		}
		// Explicit short readings can be entered without “how many”.
		for _, noun := range raw {
			switch noun {
			case "words", "codewords", "fallbacks", "values":
				asked = true
			}
		}
		if !asked {
			return "", false
		}
	}
	if len(raw) > 24 {
		return "", true
	}
	q = " " + strings.Join(raw, " ") + " "
	q = strings.ReplaceAll(q, " did you ", " did ")
	q = strings.ReplaceAll(q, " have you ", " have ")
	q = strings.ReplaceAll(q, " mind model ", " model ")
	q = strings.ReplaceAll(q, " assistant model ", " model ")
	q = strings.ReplaceAll(q, " default-path ", " default path ")
	q = strings.ReplaceAll(q, " a fallback ", " fallback ")
	inMemory := strings.Contains(q, " in memory ")
	for _, phrase := range []string{
		"can you", "could you", "would you", "how many", "how often",
		"this session", "this run", "this time", "the current session", "the current run",
		"so far", "since startup", "since launch", "right now", "at present", "in memory",
		"zchip auto", "zchip's", "zchip", "the monitor", "the dashboard", "the panel", "the guide",
	} {
		if strings.Contains(q, " "+phrase+" ") {
			q = strings.ReplaceAll(q, " "+phrase+" ", " ")
		}
	}
	// Infinitives are accepted only as the verb of a past-tense question.
	// “How many could it repair?” would require predicting a future outcome.
	past := false
	terms := make([]string, 0, 8)
	for _, w := range strings.Fields(q) {
		switch w {
		case "what", "what's", "tell", "show", "give", "report", "me", "please",
			"the", "of", "is", "was", "were", "are", "there", "has", "have", "been", "it",
			"at", "on", "in", "for", "during", "by", "now", "current", "currently",
			"total", "count", "counts", "number", "numbers", "tally", "overall",
			"shown", "displayed", "recorded", "listed":
			continue
		case "did":
			past = true
			continue
		}
		if past {
			switch w {
			case "recover", "repair", "restore", "correct", "fix":
				w = "recovered"
			case "reject":
				w = "rejected"
			case "detect", "find":
				w = "detected"
			case "check", "scan":
				w = "checked"
			case "route":
				w = "routed"
			case "take", "use":
				w = "used"
			case "fall":
				w = "fell"
			case "load":
				w = "loaded"
			case "make":
				w = "made"
			}
		}
		switch w {
		case "words", "codewords", "codeword":
			w = "word"
		case "scanned":
			w = "checked"
		case "intact", "clean", "undamaged":
			w = "valid"
		case "corrupted", "corrupt", "invalid":
			w = "damaged"
		case "restored", "repaired", "fixed", "corrected":
			w = "recovered"
		case "found":
			w = "detected"
		case "decisions":
			w = "decision"
		case "taken", "took":
			w = "used"
		case "fallbacks", "fall-back":
			w = "fallback"
		case "times", "uses":
			w = "time"
		case "certificates", "certs", "cert":
			w = "certificate"
		case "values":
			w = "value"
		case "mind", "mind's", "assistant", "assistant's", "model's":
			w = "model"
		}
		terms = append(terms, w)
	}
	key := strings.Join(terms, " ")
	// V14 identifies the monitored word format, never a routing or model field.
	if strings.Contains(" "+key+" ", " word ") {
		key = strings.TrimSpace(strings.Replace(" "+key+" ", " v14 ", " ", 1))
	}
	name := counterNoun(key)
	if inMemory && name != "words recovered" && name != "model values" {
		return "", true
	}
	return name, true
}

// Word-level recovery is in memory. There is no corresponding count of
// restored files. Distinguish all decisions from the routed subset.
func counterNoun(noun string) string {
	switch noun {
	case "checked word", "word checked":
		return "words checked"
	case "valid word", "word valid", "word passed":
		return "valid words"
	case "damaged word", "word damaged", "damaged word detected", "detected damaged word", "word detected damaged":
		return "words damaged"
	case "recovered word", "word recovered", "damaged word recovered", "recovered damaged word":
		return "words recovered"
	case "rejected word", "word rejected", "damaged word rejected", "rejected damaged word":
		return "words rejected"
	case "routing decision", "routing decision made":
		return "routing decisions"
	case "routed decision", "decision routed":
		return "routed decisions"
	case "default path", "default path time", "default path used", "time default path used", "time used default path",
		"decision used default path", "decision fell back", "fallback",
		"fallback decision", "fallback time", "used default path", "time fell back", "fell back",
		"decision used fallback", "time used fallback", "fallback used", "time fallback used", "time fallback":
		return "default path uses"
	case "valid certificate", "certificate valid", "valid research certificate", "research certificate valid",
		"research certificate", "certificate", "loaded valid certificate", "valid certificate loaded", "valid research certificate loaded":
		return "valid certificates"
	case "model value", "value model", "model value loaded", "value loaded model", "loaded model value",
		"loaded value", "value loaded", "model loaded value", "value model loaded",
		"value does model contain", "value does model", "value does loaded model contain", "value does loaded model":
		return "model values"
	}
	return ""
}
