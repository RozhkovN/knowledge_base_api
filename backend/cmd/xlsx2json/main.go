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

	payload := buildPayloadMatrix(f, targetSheet, len(rows), len(rows[2]))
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

func cellValue(f *excelize.File, sheet string, rowNum, colNum int) string {
	if rowNum <= 0 || colNum <= 0 {
		return ""
	}
	cellName, err := excelize.CoordinatesToCellName(colNum, rowNum)
	if err != nil {
		return ""
	}
	v, err := f.GetCellValue(sheet, cellName)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(v)
}

// lastNonEmptyLeft ищет в строке ближайшее непустое значение слева от колонки col (включительно).
// В эксель «направление» часто проставлено только над первым блоком специализаций этого направления;
// остальные блоки должны наследовать то же название.
func lastNonEmptyLeft(f *excelize.File, sheet string, rowNum, colNum int) string {
	for c := colNum; c >= 1; c-- {
		v := cellValue(f, sheet, rowNum, c)
		if v != "" {
			return v
		}
	}
	return ""
}

func buildPayloadMatrix(f *excelize.File, sheet string, totalRows, headerCols int) ImportPayload {
	type location struct {
		d, s, se, di int
	}
	var starts []int
	for col := 1; col <= headerCols+4; col++ {
		if normalize(cellValue(f, sheet, 3, col)) == "кафедра" {
			starts = append(starts, col)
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

	for rowNum := 4; rowNum <= totalRows; rowNum++ {
		if sn := parseSemesterNumber(cellValue(f, sheet, rowNum, 2)); sn > 0 {
			lastSemester = sn
		}
		semNum := lastSemester
		if semNum <= 0 {
			continue
		}

		for _, start := range starts {
			direction := lastNonEmptyLeft(f, sheet, 1, start)
			spec := lastNonEmptyLeft(f, sheet, 2, start)
			if direction == "" || spec == "" {
				continue
			}

			discipline := cellValue(f, sheet, rowNum, start+1)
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

			parseCompCell(f, sheet, diKey, rowNum, start, "УК", disc, compMap[diKey], lastCompByBlockAndType)
			parseCompCell(f, sheet, diKey, rowNum, start+4, "ПК", disc, compMap[diKey], lastCompByBlockAndType)
			parseCompCell(f, sheet, diKey, rowNum, start+8, "ОПК", disc, compMap[diKey], lastCompByBlockAndType)
		}
	}
	return payload
}

func parseCompCell(f *excelize.File, sheet, disciplineKey string, rowNum, base int, compLabel string, discipline *TreeDiscipline, compByKey map[string]*TreeCompetency, last map[string]string) {
	desc := cellValue(f, sheet, rowNum, base+2)
	code := cellValue(f, sheet, rowNum, base+3)
	zunType := normalize(cellValue(f, sheet, rowNum, base+4))
	text := cellValue(f, sheet, rowNum, base+5)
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
