package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

type TreeDirection struct {
	Name            string               `json:"name"`
	Specializations []TreeSpecialization `json:"specializations"`
}
type TreeSpecialization struct {
	Name      string         `json:"name"`
	Semesters []TreeSemester `json:"semesters"`
}
type TreeSemester struct {
	Number      int              `json:"number"`
	Disciplines []TreeDiscipline `json:"disciplines"`
}
type TreeDiscipline struct {
	Name         string           `json:"name"`
	Annotation   string           `json:"annotation"`
	Description  string           `json:"description"`
	Competencies []TreeCompetency `json:"competencies"`
}
type TreeCompetency struct {
	Code           string `json:"code"`
	CompetenceType int    `json:"competenceType"`
	Description    string `json:"description"`
	Knowledge      string `json:"knowledge"`
	Skills         string `json:"skills"`
	Ownership      string `json:"ownership"`
}
type ImportPayload struct {
	Directions []TreeDirection `json:"directions"`
}

func main() {
	in := flag.String("in", "проект_таблицы_2.xlsx", "input xlsx file")
	out := flag.String("out", "import_payload.json", "output json file")
	sheet := flag.String("sheet", "", "sheet name (optional, by default first sheet)")
	flag.Parse()

	f, err := excelize.OpenFile(*in)
	if err != nil {
		log.Fatalf("open xlsx: %v", err)
	}
	defer f.Close()

	targetSheet := *sheet
	if targetSheet == "" {
		sheets := f.GetSheetList()
		if len(sheets) == 0 {
			log.Fatal("xlsx has no sheets")
		}
		targetSheet = sheets[0]
	}

	rows, err := f.GetRows(targetSheet)
	if err != nil {
		log.Fatalf("read rows: %v", err)
	}
	if len(rows) < 4 {
		log.Fatal("sheet has no data rows")
	}

	payload := buildPayloadMatrix(rows)
	buf, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		log.Fatalf("marshal json: %v", err)
	}

	if err := os.WriteFile(*out, buf, 0o644); err != nil {
		log.Fatalf("write file: %v", err)
	}
	fmt.Printf("created %s\n", *out)
}

func normalize(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func compTypeFromLabel(label string) int {
	switch strings.ToUpper(strings.TrimSpace(label)) {
	case "ОПК":
		return 0
	case "УК":
		return 1
	case "ПК":
		return 2
	default:
		return -1
	}
}

func parseSemesterNumber(raw string) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	re := regexp.MustCompile(`\d+`)
	match := re.FindString(raw)
	if match == "" {
		return 0
	}
	n, err := strconv.Atoi(match)
	if err != nil {
		return 0
	}
	return n
}

func rowValue(row []string, idx int) string {
	if idx < 0 || idx >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[idx])
}

// lastNonEmptyLeft ищет в строке ближайшее непустое значение слева от колонки col (включительно).
// В эксель «направление» часто проставлено только над первым блоком специализаций этого направления;
// остальные блоки должны наследовать то же название.
func lastNonEmptyLeft(row []string, col int) string {
	for c := col; c >= 0; c-- {
		v := rowValue(row, c)
		if v != "" {
			return v
		}
	}
	return ""
}

func buildPayloadMatrix(rows [][]string) ImportPayload {
	type location struct {
		d, s, se, di int
	}
	headerRow := rows[2]
	var starts []int
	for i, v := range headerRow {
		if normalize(v) == "кафедра" {
			starts = append(starts, i)
		}
	}
	if len(starts) == 0 {
		return ImportPayload{Directions: []TreeDirection{}}
	}

	dirMap := map[string]int{}
	specMap := map[string]int{}
	semMap := map[string]int{}
	discMap := map[string]int{}
	discLoc := map[string]location{}
	compMap := map[string]map[string]*TreeCompetency{}
	payload := ImportPayload{Directions: []TreeDirection{}}
	lastDisciplineByBlock := map[int]string{}
	lastCompByBlockAndType := map[string]string{}
	// В таблице «СЕМЕСТР» заполнен только на строках-разделителях; ниже по листу ячейка пустая,
	// но строки всё ещё относятся к тому же семестру — переносим номер вниз.
	lastSemester := 0

	for _, row := range rows[3:] {
		if sn := parseSemesterNumber(rowValue(row, 1)); sn > 0 {
			lastSemester = sn
		}
		semNum := lastSemester
		if semNum <= 0 {
			continue
		}

		for _, start := range starts {
			direction := lastNonEmptyLeft(rows[0], start)
			spec := lastNonEmptyLeft(rows[1], start)
			if direction == "" || spec == "" {
				continue
			}

			discipline := rowValue(row, start+1)
			dKey := direction
			sKey := dKey + "::" + spec
			seKey := sKey + "::" + strconv.Itoa(semNum)

			dIdx, ok := dirMap[dKey]
			if !ok {
				payload.Directions = append(payload.Directions, TreeDirection{Name: direction})
				dIdx = len(payload.Directions) - 1
				dirMap[dKey] = dIdx
			}
			sIdx, ok := specMap[sKey]
			if !ok {
				payload.Directions[dIdx].Specializations = append(payload.Directions[dIdx].Specializations, TreeSpecialization{Name: spec})
				sIdx = len(payload.Directions[dIdx].Specializations) - 1
				specMap[sKey] = sIdx
			}
			seIdx, ok := semMap[seKey]
			if !ok {
				payload.Directions[dIdx].Specializations[sIdx].Semesters = append(payload.Directions[dIdx].Specializations[sIdx].Semesters, TreeSemester{Number: semNum})
				seIdx = len(payload.Directions[dIdx].Specializations[sIdx].Semesters) - 1
				semMap[seKey] = seIdx
			}

			if discipline != "" {
				diKey := seKey + "::" + discipline
				if _, ok := discMap[diKey]; !ok {
					payload.Directions[dIdx].Specializations[sIdx].Semesters[seIdx].Disciplines = append(
						payload.Directions[dIdx].Specializations[sIdx].Semesters[seIdx].Disciplines,
						TreeDiscipline{Name: discipline},
					)
					discMap[diKey] = len(payload.Directions[dIdx].Specializations[sIdx].Semesters[seIdx].Disciplines) - 1
					discLoc[diKey] = location{d: dIdx, s: sIdx, se: seIdx, di: discMap[diKey]}
				}
				lastDisciplineByBlock[start] = diKey
			}

			diKey := lastDisciplineByBlock[start]
			if diKey == "" {
				continue
			}
			loc := discLoc[diKey]
			disc := &payload.Directions[loc.d].Specializations[loc.s].Semesters[loc.se].Disciplines[loc.di]
			if _, ok := compMap[diKey]; !ok {
				compMap[diKey] = map[string]*TreeCompetency{}
			}

			parseCompCell(diKey, start, "УК", row, disc, compMap[diKey], lastCompByBlockAndType)
			parseCompCell(diKey, start+4, "ПК", row, disc, compMap[diKey], lastCompByBlockAndType)
			parseCompCell(diKey, start+8, "ОПК", row, disc, compMap[diKey], lastCompByBlockAndType)
		}
	}
	return payload
}

func parseCompCell(disciplineKey string, base int, compLabel string, row []string, discipline *TreeDiscipline, compByKey map[string]*TreeCompetency, last map[string]string) {
	desc := rowValue(row, base+2)
	code := rowValue(row, base+3)
	zunType := normalize(rowValue(row, base+4))
	text := rowValue(row, base+5)
	compType := compTypeFromLabel(compLabel)
	if compType < 0 {
		return
	}

	// Состояние «последней компетенции» привязываем к дисциплине, иначе при смене предмета
	// last указывает на код из compByKey другой дисциплины → nil и паника.
	lastKey := disciplineKey + "|" + strconv.Itoa(base) + "|" + compLabel
	if desc != "" || code != "" {
		if code == "" {
			code = compLabel + "-" + strconv.Itoa(len(compByKey)+1)
		}
		key := compLabel + "::" + code
		c, ok := compByKey[key]
		if !ok {
			discipline.Competencies = append(discipline.Competencies, TreeCompetency{
				Code:           code,
				CompetenceType: compType,
				Description:    desc,
			})
			c = &discipline.Competencies[len(discipline.Competencies)-1]
			compByKey[key] = c
		}
		if desc != "" {
			c.Description = desc
		}
		last[lastKey] = key
	}

	key := last[lastKey]
	if key == "" || text == "" {
		return
	}
	c := compByKey[key]
	if c == nil {
		return
	}
	switch {
	case strings.Contains(zunType, "знан"):
		c.Knowledge = text
	case strings.Contains(zunType, "умен"):
		c.Skills = text
	case strings.Contains(zunType, "навык"), strings.Contains(zunType, "влад"):
		c.Ownership = text
	}
}
