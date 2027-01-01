package images

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Advisory only. Matching a literal is not proof of the statement it accompanies.
type quantityWarning struct {
	Path  string `json:"path"`
	Value string `json:"value"`
}

var (
	quantityRE  = regexp.MustCompile(`(?i)[$€£₫]\s*\d+(?:[.,]\d+)*|\d+(?:[.,]\d+)*\s*(?:%|‰|°[cf]|điểm phần trăm|phần trăm|percentage points?|percent|triệu đồng|tỷ đồng|triệu|tỷ|nghìn|đồng|vnd|usd|eur|₫|[$€£]|lượt mượn|đầu sách|lượt|thành viên|người|bạn|hồ sơ|doanh nghiệp|khách hàng|khách|đơn hàng|sản phẩm|học sinh|sinh viên|giây|phút|giờ|ngày|tuần|tháng|năm|tuổi|seconds?|minutes?|hours?|days?|weeks?|months?|years?|users?|orders?|people|customers?|million|billion|km|kg|mg|cm|gb|mb|ms|m²|đ)`)
	durationRE  = regexp.MustCompile(`(?i)(giây|phút|giờ|ngày|tuần|tháng|năm|tuổi|seconds?|minutes?|hours?|days?|weeks?|months?|years?)$`)
	ratioRE     = regexp.MustCompile(`(?i)(\d+)\s*(?:/|trong số|trên tổng số|out of)\s*(\d+)`)
	countUnitRE = regexp.MustCompile(`(?i)^\s+(thành viên|người|bạn|hồ sơ|khách hàng|đơn hàng|học sinh|sinh viên|users?|orders?|people|customers?)(?:$|[^\pL])`)
	monthlyRE   = regexp.MustCompile(`(?i)tháng\s+(\d{1,2})\s+có\s+(\d+)\s+(lượt mượn|lượt|đơn hàng|sản phẩm|khách hàng)(?:$|[^\pL])`)
	changeRE    = regexp.MustCompile(`(?i)(?:từ|from)\s*(\d+(?:[.,]\d+)?)\s*%\s*(?:lên|xuống|đến|to)\s*(\d+(?:[.,]\d+)?)\s*%`)
)

func eachQuantity(text string, visit func(string)) {
	for _, span := range quantityRE.FindAllStringIndex(text, -1) {
		before, _ := utf8.DecodeLastRuneInString(text[:span[0]])
		after, _ := utf8.DecodeRuneInString(text[span[1]:])
		last, _ := utf8.DecodeLastRuneInString(text[:span[1]])
		if unicode.IsLetter(before) || unicode.IsLetter(last) && unicode.IsLetter(after) {
			continue
		}
		visit(text[span[0]:span[1]])
	}
}

func quantityKey(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), ""))
}

// Only derive values from explicit relations. Never pair arbitrary numbers
// from unrelated sentences. Ambiguous formatting is left for the reader.
func derivedQuantities(text string, known map[string]bool) {
	add := func(v float64, units ...string) {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return
		}
		s := strconv.FormatFloat(math.Abs(v), 'f', 6, 64)
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
		for _, u := range units {
			known[s+u] = true
			known[strings.ReplaceAll(s, ".", ",")+u] = true
		}
	}
	for _, m := range ratioRE.FindAllStringSubmatchIndex(text, -1) {
		left, right := text[:m[0]], text[m[1]:]
		before, _ := utf8.DecodeLastRuneInString(left)
		after, _ := utf8.DecodeRuneInString(right)
		if unicode.IsLetter(before) || unicode.IsLetter(after) || before == '/' || after == '/' || after == '%' ||
			len(left) >= 2 && strings.ContainsRune(".,", before) && left[len(left)-2] >= '0' && left[len(left)-2] <= '9' ||
			len(right) >= 2 && strings.ContainsRune(".,", after) && right[1] >= '0' && right[1] <= '9' {
			continue
		}
		a, b := quantityNumber(text[m[2]:m[3]]), quantityNumber(text[m[4]:m[5]])
		if b > 0 && a <= b {
			add(a*100/b, "%", "phầntrăm", "percent")
			if unit := countUnitRE.FindStringSubmatch(right); unit != nil {
				add(a, quantityKey(unit[1]))
			}
		}
	}
	// Restrict differences to consecutive, explicitly labeled monthly observations.
	var prevMonth, prevValue float64
	var prevUnit string
	for _, m := range monthlyRE.FindAllStringSubmatch(text, -1) {
		month, value, unit := quantityNumber(m[1]), quantityNumber(m[2]), quantityKey(m[3])
		if prevMonth >= 1 && month <= 12 && month == prevMonth+1 && unit == prevUnit {
			add(value-prevValue, unit)
			if unit == "lượtmượn" {
				add(value-prevValue, "lượt")
			}
		}
		prevMonth, prevValue, prevUnit = month, value, unit
	}
	for _, m := range changeRE.FindAllStringSubmatch(text, -1) {
		a, b := quantityNumber(m[1]), quantityNumber(m[2])
		add(b-a, "điểmphầntrăm", "percentagepoints", "percentagepoint")
		if a > 0 {
			add((b-a)*100/a, "%", "phầntrăm", "percent")
		}
	}
}

func quantityNumber(s string) float64 {
	v, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", "."), 64)
	if err != nil || v > 1e12 {
		return math.NaN()
	}
	return v
}

// Recompute on every response, including old drafts and edits. Neither origin
// nor a browser-supplied quote can suppress an unmatched quantity.
func (s contentSnapshot) quantityWarnings() []quantityWarning {
	known := map[string]bool{}
	for _, text := range []string{s.Input.Source, s.Input.Prompt} {
		eachQuantity(text, func(v string) { known[quantityKey(v)] = true })
		if !s.Input.Manual {
			derivedQuantities(text, known)
		}
	}
	for _, brief := range []string{s.Input.Audience, s.Input.Goal} {
		eachQuantity(brief, func(v string) {
			if durationRE.MatchString(v) {
				known[quantityKey(v)] = true
			}
		})
	}
	var warnings []quantityWarning
	check := func(path, text string) {
		seen := map[string]bool{}
		eachQuantity(text, func(v string) {
			key := quantityKey(v)
			if known[key] || seen[key] {
				return
			}
			warnings = append(warnings, quantityWarning{path, v})
			seen[key] = true
		})
	}
	check(fieldTitle, s.Draft.Title)
	check("subtitle", s.Draft.Subtitle)
	for i, g := range s.Draft.Sections {
		if g.Excluded {
			continue
		}
		prefix := fmt.Sprintf("sections[%d]", i)
		visible := len(g.Items) == 0
		for j, item := range g.Items {
			if item.Excluded {
				continue
			}
			visible = true
			itemPath := fmt.Sprintf("%s.items[%d]", prefix, j)
			check(itemPath+".label", item.Label)
			check(itemPath+".description", item.Description)
		}
		if visible {
			check(prefix+".heading", g.Heading)
		}
	}
	return warnings
}
