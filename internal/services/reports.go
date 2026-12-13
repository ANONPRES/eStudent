package services

import (
	p "estudent/internal/platform"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var reportLower = regexp.MustCompile(`(?i)(не\s+нижче|не\s+ниже|щонайменше|не\s+менше|не\s+меньше|від|от|>=|≥|вище|выш[ек]+|більше|больше|понад|>)\s*(?:ніж|за|чем)?\s*([0-9]+(?:[.,][0-9]+)?)`)
var reportUpper = regexp.MustCompile(`(?i)(не\s+вище|не\s+выше|не\s+більше|не\s+больше|до|<=|≤|нижче|ниже|менше|меньше|<)\s*(?:ніж|за|чем)?\s*([0-9]+(?:[.,][0-9]+)?)`)

func containsAny(s string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}
func isStudentReportQuestion(q string) bool {
	q = strings.ToLower(q)
	people := containsAny(q, "студент", "здобувач", "учн")
	request := containsAny(q, "спис", "перел", "покаж", "дай", "дайте", "виведи", "выведи", "які", "какие")
	return (people && request) || (containsAny(q, "відоміст", "ведомост") && containsAny(q, "сформ", "покаж", "дай", "отрим", "спис"))
}
func normalizedReportName(s string) string {
	return strings.NewReplacer("-", "", "–", "", " ", "", "_", "").Replace(strings.ToLower(s))
}

func reportComparisonMatch(rx *regexp.Regexp, text string) []string {
	for _, m := range rx.FindAllStringSubmatchIndex(text, -1) {
		prefix := strings.TrimSpace(text[:m[0]])
		op := text[m[2]:m[3]]
		if (prefix == "не" || strings.HasSuffix(prefix, " не")) && !strings.HasPrefix(op, "не ") {
			continue
		}
		return []string{text[m[0]:m[1]], op, text[m[4]:m[5]]}
	}
	return nil
}

// Parse explicit constraints independently from the model. No SQL is generated.
func explicitReportFilter(q string, f *AIFilter, directory p.Row, grades []p.Row) *AIFilter {
	if f == nil {
		f = &AIFilter{}
	}
	text := strings.ToLower(q)
	lower := reportComparisonMatch(reportLower, text)
	upper := reportComparisonMatch(reportUpper, text)
	if len(lower) > 0 && len(upper) == 0 {
		f.MaxGrade = 0
		f.HasMax = false
		f.MaxExclusive = false
	}
	if len(upper) > 0 && len(lower) == 0 {
		f.MinGrade = 0
		f.HasMin = false
		f.MinExclusive = false
	}
	if match := lower; len(match) > 0 {
		f.MinGrade, _ = strconv.ParseFloat(strings.ReplaceAll(match[2], ",", "."), 64)
		f.HasMin = true
		f.MinExclusive = containsAny(match[1], "вище", "выш", "більше", "больше", "понад", ">") && !containsAny(match[1], "не ", "=", "≥")
	}
	if match := upper; len(match) > 0 {
		f.MaxGrade, _ = strconv.ParseFloat(strings.ReplaceAll(match[2], ",", "."), 64)
		f.HasMax = true
		f.MaxExclusive = containsAny(match[1], "нижче", "ниже", "менше", "меньше", "<") && !containsAny(match[1], "не ", "=", "≤")
	}
	if len(lower) == 0 && len(upper) == 0 && !containsAny(text, "оцін", "оцен", "бал", "grade", "score") {
		f.MinGrade = 0
		f.MaxGrade = 0
		f.HasMin = false
		f.HasMax = false
		f.MinExclusive = false
		f.MaxExclusive = false
	}
	if (f.HasMin || f.HasMax || f.MinGrade > 0 || f.MaxGrade > 0) && f.MinGrade <= 5 && f.MaxGrade <= 5 {
		f.Scale = 5
	}
	if f.MinGrade > 5 || f.MaxGrade > 5 {
		f.Scale = 100
	}
	if containsAny(text, "100-бал", "100 бал", "100-баль", "100 баль") {
		f.Scale = 100
	} else if containsAny(text, "5-бал", "5 бал", "5-баль", "5 баль") {
		f.Scale = 5
	}
	if f.Scale != 5 && f.Scale != 100 {
		f.Scale = 5
		for _, g := range grades {
			if p.Num(g["scale"]) == 100 {
				f.Scale = 100
				break
			}
		}
	}
	if containsAny(text, "середн", "средн", "average") {
		f.Mode = "average"
	} else if f.HasMin || f.HasMax || f.MinGrade > 0 || f.MaxGrade > 0 {
		f.Mode = "any"
	}
	f.Missing = containsAny(text, "ненадан", "нездан", "не здан", "не здав", "не сдав", "борг", "долг", "невиконан", "невыполнен")
	normalized := normalizedReportName(text)
	namedGroup := false
	for _, g := range rowList(directory["groups"]) {
		if name := normalizedReportName(p.Str(g["name"])); name != "" && strings.Contains(normalized, name) {
			f.GroupID = p.Num(g["id"])
			namedGroup = true
			break
		}
	}
	if !namedGroup && !containsAny(text, "груп", "group") {
		f.GroupID = 0
	}
	namedSubject := false
	for _, subject := range rowList(directory["subjects"]) {
		if name := strings.ToLower(p.Str(subject["name"])); name != "" && strings.Contains(text, name) {
			f.SubjectID = p.Num(subject["id"])
			namedSubject = true
			break
		}
	}
	subjectText := strings.NewReplacer("з оцінками", "", "із оцінками", "", "з балами", "").Replace(text)
	if !namedSubject && !containsAny(subjectText, "предмет", "дисципл", " з ", " по ") {
		f.SubjectID = 0
	}
	return f
}
func reportGradeMatches(score float64, f *AIFilter) bool {
	if (f.HasMin || f.MinGrade > 0) && (score < f.MinGrade || (f.MinExclusive && score == f.MinGrade)) {
		return false
	}
	if (f.HasMax || f.MaxGrade > 0) && (score > f.MaxGrade || (f.MaxExclusive && score == f.MaxGrade)) {
		return false
	}
	return true
}
func buildReport(students, grades []p.Row, homework p.Row, filter *AIFilter) []p.Row {
	if filter == nil {
		filter = &AIFilter{}
	}
	scale := filter.Scale
	if scale != 5 && scale != 100 {
		scale = 5
		if filter.MinGrade > 5 || filter.MaxGrade > 5 {
			scale = 100
		}
	}
	assignments, subs := rowList(homework["assignments"]), rowList(homework["submissions"])
	out := []p.Row{}
	for _, student := range students {
		id, group := p.Num(student["id"]), p.Num(student["group_id"])
		if filter.GroupID > 0 && filter.GroupID != group {
			continue
		}
		var sum float64
		count, matched := 0, 0
		best := -1.0
		values := []int64{}
		for _, g := range grades {
			gs := p.Num(g["scale"])
			if gs == 0 {
				gs = 5
			}
			if p.Num(g["student_id"]) != id || gs != scale || (filter.SubjectID > 0 && p.Num(g["subject_id"]) != filter.SubjectID) {
				continue
			}
			value := float64(p.Num(g["value"]))
			sum += value
			count++
			if reportGradeMatches(value, filter) {
				matched++
				values = append(values, int64(value))
				if value > best {
					best = value
				}
			}
		}
		var average float64
		if count > 0 {
			average = sum / float64(count)
		}
		constrained := filter.HasMin || filter.HasMax || filter.MinGrade > 0 || filter.MaxGrade > 0
		if constrained {
			if filter.Mode == "any" {
				if matched == 0 {
					continue
				}
			} else if count == 0 || !reportGradeMatches(average, filter) {
				continue
			}
		}
		missing := 0
		for _, assignment := range assignments {
			if p.Num(assignment["group_id"]) != group || (filter.SubjectID > 0 && p.Num(assignment["subject_id"]) != filter.SubjectID) {
				continue
			}
			submitted := false
			for _, sub := range subs {
				if p.Num(sub["student_id"]) == id && p.Num(sub["assignment_id"]) == p.Num(assignment["id"]) {
					submitted = true
					break
				}
			}
			if !submitted {
				missing++
			}
		}
		if filter.Missing && missing == 0 {
			continue
		}
		var avg, score any
		if count > 0 {
			avg = average
			score = average
			if filter.Mode == "any" && matched > 0 {
				score = best
			}
		}
		out = append(out, p.Row{"student_id": id, "name": student["name"], "group_id": group, "average": avg, "score": score, "scale": scale, "grade_count": count, "matching_grades": values, "missing_homework": missing})
	}
	return out
}
func reportDescription(f *AIFilter, count int) string {
	criterion := "середній бал"
	if f.Mode == "any" {
		criterion = "окрема оцінка"
	}
	if f.HasMin || f.MinGrade > 0 {
		op := ">="
		if f.MinExclusive {
			op = ">"
		}
		criterion += fmt.Sprintf(" %s %g", op, f.MinGrade)
	}
	if f.HasMax || f.MaxGrade > 0 {
		op := "<="
		if f.MaxExclusive {
			op = "<"
		}
		criterion += fmt.Sprintf(" %s %g", op, f.MaxGrade)
	}
	return fmt.Sprintf("Знайдено студентів: %d. Умова: %s, шкала %d балів. Дані взято з журналу; оцінки з іншої шкали не перераховуються.", count, criterion, f.Scale)
}
