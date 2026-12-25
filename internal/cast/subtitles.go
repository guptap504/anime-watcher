package cast

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// ConvertToWebVTT converts WebVTT, SRT, or ASS/SSA subtitle text into clean WebVTT
// suitable for Chromecast's Default Media Receiver.
func ConvertToWebVTT(raw string) string {
	// Strip UTF-8 BOM if present.
	raw = strings.TrimPrefix(raw, "\xef\xbb\xbf")
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "WEBVTT\n\n"
	}

	if strings.HasPrefix(trimmed, "WEBVTT") {
		return trimmed + "\n"
	}
	if strings.Contains(trimmed, "[Events]") || strings.Contains(trimmed, "\nDialogue:") || strings.HasPrefix(trimmed, "Dialogue:") {
		return assToWebVTT(trimmed)
	}
	return srtToWebVTT(trimmed)
}

func srtToWebVTT(srt string) string {
	lines := strings.Split(srt, "\n")
	var out strings.Builder
	out.WriteString("WEBVTT\n\n")
	for _, line := range lines {
		if strings.Contains(line, "-->") {
			line = strings.ReplaceAll(line, ",", ".")
		}
		out.WriteString(line)
		out.WriteByte('\n')
	}
	return out.String()
}

type vttCue struct {
	startMS int
	endMS   int
	text    string
}

func assToWebVTT(ass string) string {
	lines := strings.Split(ass, "\n")
	inEvents := false
	startIdx := 1
	endIdx := 2
	textIdx := 9
	formatFields := 10

	var cues []vttCue
	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			inEvents = strings.EqualFold(line, "[Events]")
			continue
		}
		if !inEvents && !strings.HasPrefix(line, "Dialogue:") {
			continue
		}
		if strings.HasPrefix(line, "Format:") {
			rest := strings.TrimSpace(strings.TrimPrefix(line, "Format:"))
			parts := strings.Split(rest, ",")
			formatFields = len(parts)
			for i, p := range parts {
				switch strings.ToLower(strings.TrimSpace(p)) {
				case "start":
					startIdx = i
				case "end":
					endIdx = i
				case "text":
					textIdx = i
				}
			}
			continue
		}
		if !strings.HasPrefix(line, "Dialogue:") {
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(line, "Dialogue:"))
		parts := strings.SplitN(rest, ",", formatFields)
		if len(parts) <= textIdx || len(parts) <= startIdx || len(parts) <= endIdx {
			continue
		}
		st, ok1 := parseASSTimeMS(parts[startIdx])
		en, ok2 := parseASSTimeMS(parts[endIdx])
		if !ok1 || !ok2 || en <= st {
			continue
		}
		txt := cleanASSText(parts[textIdx])
		if txt == "" {
			continue
		}
		cues = append(cues, vttCue{startMS: st, endMS: en, text: txt})
	}

	sort.SliceStable(cues, func(i, j int) bool {
		if cues[i].startMS != cues[j].startMS {
			return cues[i].startMS < cues[j].startMS
		}
		return cues[i].endMS < cues[j].endMS
	})

	var out strings.Builder
	out.WriteString("WEBVTT\n\n")
	for _, c := range cues {
		out.WriteString(formatVTTTime(c.startMS))
		out.WriteString(" --> ")
		out.WriteString(formatVTTTime(c.endMS))
		out.WriteByte('\n')
		out.WriteString(c.text)
		out.WriteString("\n\n")
	}
	return out.String()
}

// parseASSTimeMS parses ASS timestamp "H:MM:SS.cc" into milliseconds.
func parseASSTimeMS(s string) (int, bool) {
	s = strings.TrimSpace(s)
	parts := strings.Split(s, ":")
	if len(parts) != 3 {
		return 0, false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	secParts := strings.SplitN(parts[2], ".", 2)
	sec, err3 := strconv.Atoi(secParts[0])
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, false
	}
	ms := 0
	if len(secParts) == 2 {
		frac := secParts[1]
		switch len(frac) {
		case 1:
			v, _ := strconv.Atoi(frac)
			ms = v * 100
		case 2:
			v, _ := strconv.Atoi(frac)
			ms = v * 10
		default:
			v, _ := strconv.Atoi(frac[:3])
			ms = v
		}
	}
	return ((h*60+m)*60+sec)*1000 + ms, true
}

func formatVTTTime(ms int) string {
	if ms < 0 {
		ms = 0
	}
	h := ms / 3600000
	ms %= 3600000
	m := ms / 60000
	ms %= 60000
	s := ms / 1000
	ms %= 1000
	return fmt.Sprintf("%02d:%02d:%02d.%03d", h, m, s, ms)
}

func cleanASSText(raw string) string {
	// Skip vector drawing commands {\p1}...{\p0}
	if strings.Contains(raw, `\p1`) || strings.Contains(raw, `\p2`) {
		return ""
	}
	var b strings.Builder
	b.Grow(len(raw))
	inBrace := false
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if ch == '{' {
			inBrace = true
			continue
		}
		if ch == '}' {
			inBrace = false
			continue
		}
		if inBrace {
			continue
		}
		if ch == '\\' && i+1 < len(raw) {
			nx := raw[i+1]
			switch nx {
			case 'N', 'n':
				b.WriteByte('\n')
				i++
				continue
			case 'h':
				b.WriteByte(' ')
				i++
				continue
			}
		}
		b.WriteByte(ch)
	}
	return strings.TrimSpace(b.String())
}
