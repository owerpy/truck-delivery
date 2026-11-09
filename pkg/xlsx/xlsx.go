// Package xlsx — минимальная запись файлов Excel (.xlsx).
//
// Зачем свой код, а не готовая библиотека: нам нужна одна операция — выгрузить
// таблицу с заголовком. Формат xlsx — это zip с несколькими XML внутри, и всё
// нужное есть в стандартной библиотеке. Так в проекте не появляется зависимость
// на несколько мегабайт ради отчётов.
//
// Почему не CSV: в отчётах кириллица и телефоны. Excel открывает CSV в системной
// кодировке и разбивает строки по запятой или по точке с запятой в зависимости
// от настроек Windows, а длинные номера превращает в 9,98905E+11. В xlsx
// кодировка и типы заданы явно, и файл открывается одинаково везде.
package xlsx

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
)

// Column — колонка отчёта: заголовок и ширина в символах.
type Column struct {
	Title string
	Width float64
}

// Sheet собирает один лист.
type Sheet struct {
	name    string
	cols    []Column
	rows    []string // уже готовые XML-строки <row>…</row>
	rowNum  int
	hasHead bool
}

// New создаёт лист с заданным именем.
func New(name string) *Sheet {
	return &Sheet{name: sheetName(name)}
}

// Header задаёт шапку. Вызывается один раз, до строк данных.
func (s *Sheet) Header(cols ...Column) {
	s.cols = cols
	s.rowNum++
	var b strings.Builder
	fmt.Fprintf(&b, `<row r="%d" ht="22" customHeight="1">`, s.rowNum)
	for i, c := range cols {
		fmt.Fprintf(&b, `<c r="%s%d" s="1" t="inlineStr"><is><t>%s</t></is></c>`,
			colRef(i), s.rowNum, escape(c.Title))
	}
	b.WriteString(`</row>`)
	s.rows = append(s.rows, b.String())
	s.hasHead = true
}

// Row добавляет строку. Поддерживаются строки, числа, time.Time и bool;
// nil выводится пустой ячейкой.
func (s *Sheet) Row(values ...any) {
	s.rowNum++
	var b strings.Builder
	fmt.Fprintf(&b, `<row r="%d">`, s.rowNum)
	for i, v := range values {
		b.WriteString(cell(colRef(i), s.rowNum, v))
	}
	b.WriteString(`</row>`)
	s.rows = append(s.rows, b.String())
}

// Write записывает готовый файл.
func (s *Sheet) Write(w io.Writer) error {
	z := zip.NewWriter(w)
	files := []struct{ name, body string }{
		{"[Content_Types].xml", contentTypes},
		{"_rels/.rels", rootRels},
		{"xl/workbook.xml", s.workbook()},
		{"xl/_rels/workbook.xml.rels", workbookRels},
		{"xl/styles.xml", styles},
		{"xl/worksheets/sheet1.xml", s.sheetXML()},
	}
	for _, f := range files {
		fw, err := z.Create(f.name)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(fw, f.body); err != nil {
			return err
		}
	}
	return z.Close()
}

func (s *Sheet) workbook() string {
	return xmlHead + `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" ` +
		`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` +
		`<sheets><sheet name="` + escape(s.name) + `" sheetId="1" r:id="rId1"/></sheets></workbook>`
}

func (s *Sheet) sheetXML() string {
	var b strings.Builder
	b.WriteString(xmlHead)
	b.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)

	if s.hasHead {
		// Шапка остаётся на месте при прокрутке — в отчёте на тысячи строк
		// иначе не понять, что за колонка.
		b.WriteString(`<sheetViews><sheetView workbookViewId="0" tabSelected="1">`)
		b.WriteString(`<pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/>`)
		b.WriteString(`</sheetView></sheetViews>`)
	}

	if len(s.cols) > 0 {
		b.WriteString(`<cols>`)
		for i, c := range s.cols {
			w := c.Width
			if w <= 0 {
				w = 16
			}
			fmt.Fprintf(&b, `<col min="%d" max="%d" width="%.1f" customWidth="1"/>`, i+1, i+1, w)
		}
		b.WriteString(`</cols>`)
	}

	b.WriteString(`<sheetData>`)
	for _, r := range s.rows {
		b.WriteString(r)
	}
	b.WriteString(`</sheetData>`)

	// Автофильтр по шапке: отчёт сразу можно фильтровать и сортировать.
	if s.hasHead && len(s.cols) > 0 && s.rowNum > 1 {
		fmt.Fprintf(&b, `<autoFilter ref="A1:%s%d"/>`, colRef(len(s.cols)-1), s.rowNum)
	}
	b.WriteString(`</worksheet>`)
	return b.String()
}

func cell(ref string, row int, v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		if x == "" {
			return ""
		}
		return fmt.Sprintf(`<c r="%s%d" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`,
			ref, row, escape(x))
	case bool:
		s := "нет"
		if x {
			s = "да"
		}
		return fmt.Sprintf(`<c r="%s%d" t="inlineStr"><is><t>%s</t></is></c>`, ref, row, s)
	case time.Time:
		if x.IsZero() {
			return ""
		}
		return fmt.Sprintf(`<c r="%s%d" s="2"><v>%s</v></c>`,
			ref, row, strconv.FormatFloat(excelDate(x), 'f', 10, 64))
	case int:
		return fmt.Sprintf(`<c r="%s%d"><v>%d</v></c>`, ref, row, x)
	case int64:
		return fmt.Sprintf(`<c r="%s%d"><v>%d</v></c>`, ref, row, x)
	case float64:
		return fmt.Sprintf(`<c r="%s%d"><v>%s</v></c>`, ref, row,
			strconv.FormatFloat(x, 'f', -1, 64))
	default:
		return cell(ref, row, fmt.Sprint(x))
	}
}

// excelDate — число дней от нулевой даты Excel. 1899-12-30, а не 31-е:
// в Excel есть несуществующее 29 февраля 1900 года, и смещение это учитывает.
//
// Округляем до целых секунд: доля дня — число с плавающей точкой, и без
// округления 14:35:00 превращается в 14:35:00.01.
func excelDate(t time.Time) float64 {
	base := time.Date(1899, 12, 30, 0, 0, 0, 0, t.Location())
	const secPerDay = 24 * 60 * 60
	sec := math.Round(t.Sub(base).Seconds())
	return sec / secPerDay
}

// colRef — номер колонки в вид A, B, … Z, AA, AB.
func colRef(i int) string {
	s := ""
	for i >= 0 {
		s = string(rune('A'+i%26)) + s
		i = i/26 - 1
	}
	return s
}

// escape экранирует XML и выбрасывает управляющие символы: XML 1.0 их
// не допускает, а Excel на таком файле ругается «нечитаемое содержимое».
func escape(s string) string {
	clean := strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return r
		}
		if r < 0x20 || (r >= 0x7F && r <= 0x9F) || r == 0xFFFE || r == 0xFFFF {
			return -1
		}
		return r
	}, s)
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(clean))
	return b.String()
}

// sheetName приводит имя листа к тому, что допускает Excel:
// не длиннее 31 символа и без : \ / ? * [ ]
func sheetName(n string) string {
	n = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`:\/?*[]`, r) {
			return '-'
		}
		return r
	}, n)
	rs := []rune(n)
	if len(rs) > 31 {
		rs = rs[:31]
	}
	if len(rs) == 0 {
		return "Лист1"
	}
	return string(rs)
}

const xmlHead = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`

const contentTypes = xmlHead + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
	`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
	`<Default Extension="xml" ContentType="application/xml"/>` +
	`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
	`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>` +
	`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>` +
	`</Types>`

const rootRels = xmlHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
	`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>` +
	`</Relationships>`

const workbookRels = xmlHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
	`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>` +
	`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>` +
	`</Relationships>`

// Три стиля: 0 — обычный, 1 — шапка (жирный, синяя заливка, белый текст),
// 2 — дата и время.
const styles = xmlHead + `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
	`<numFmts count="1"><numFmt numFmtId="164" formatCode="DD.MM.YYYY HH:MM"/></numFmts>` +
	`<fonts count="2">` +
	`<font><sz val="11"/><name val="Calibri"/></font>` +
	`<font><b/><sz val="11"/><color rgb="FFFFFFFF"/><name val="Calibri"/></font>` +
	`</fonts>` +
	`<fills count="3">` +
	`<fill><patternFill patternType="none"/></fill>` +
	`<fill><patternFill patternType="gray125"/></fill>` +
	`<fill><patternFill patternType="solid"><fgColor rgb="FF1565C0"/><bgColor indexed="64"/></patternFill></fill>` +
	`</fills>` +
	`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
	`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
	`<cellXfs count="3">` +
	`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>` +
	`<xf numFmtId="0" fontId="1" fillId="2" borderId="0" xfId="0" applyFont="1" applyFill="1" applyAlignment="1">` +
	`<alignment vertical="center"/></xf>` +
	`<xf numFmtId="164" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` +
	`</cellXfs>` +
	`<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>` +
	`</styleSheet>`
