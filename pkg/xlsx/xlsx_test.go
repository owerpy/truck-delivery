package xlsx

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
	"time"
)

// Файл xlsx собирается вручную, поэтому тест фиксирует то, на чём Excel
// обычно ломается: состав архива, экранирование и перевод даты в число.
func TestWriteProducesValidWorkbook(t *testing.T) {
	s := New("Пользователи")
	s.Header(
		Column{Title: "Телефон", Width: 18},
		Column{Title: "ФИО", Width: 28},
		Column{Title: "Дата", Width: 18},
	)
	s.Row("+998901234567", `Кавычки "ёлочки" & <теги>`, time.Date(2026, 11, 9, 14, 35, 0, 0, time.UTC))
	s.Row("", "Управляющий символ:\x07 тут", nil)

	var buf bytes.Buffer
	if err := s.Write(&buf); err != nil {
		t.Fatal(err)
	}

	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatalf("получился не zip: %v", err)
	}
	parts := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		parts[f.Name] = string(b)
	}

	// Без любой из этих частей Excel скажет «файл повреждён».
	for _, want := range []string{
		"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml",
		"xl/_rels/workbook.xml.rels", "xl/styles.xml", "xl/worksheets/sheet1.xml",
	} {
		if _, ok := parts[want]; !ok {
			t.Errorf("в архиве нет %s", want)
		}
	}

	sheet := parts["xl/worksheets/sheet1.xml"]
	if !strings.Contains(sheet, `&#34;ёлочки&#34; &amp; &lt;теги&gt;`) {
		t.Error("спецсимволы не экранированы — Excel откажется открыть файл")
	}
	if strings.ContainsRune(sheet, '\x07') {
		t.Error("управляющий символ попал в XML")
	}
	// 9 ноября 2026, 14:35 — 46335.6076388889 дня от нулевой даты Excel.
	if !strings.Contains(sheet, "46335.607") {
		t.Error("дата не превратилась в число Excel")
	}
	if !strings.Contains(sheet, `state="frozen"`) {
		t.Error("шапка не закреплена")
	}
	if !strings.Contains(sheet, `<autoFilter ref="A1:C3"/>`) {
		t.Error("автофильтр не на всю таблицу")
	}
	if !strings.Contains(parts["xl/workbook.xml"], `name="Пользователи"`) {
		t.Error("имя листа потерялось")
	}
}

func TestColRef(t *testing.T) {
	cases := map[int]string{0: "A", 1: "B", 25: "Z", 26: "AA", 27: "AB", 51: "AZ", 701: "ZZ", 702: "AAA"}
	for i, want := range cases {
		if got := colRef(i); got != want {
			t.Errorf("colRef(%d) = %s, ожидали %s", i, got, want)
		}
	}
}

// Имя листа Excel не принимает длиннее 31 символа и со служебными знаками.
func TestSheetName(t *testing.T) {
	if got := sheetName("Отчёт/за [ноябрь]"); strings.ContainsAny(got, `:\/?*[]`) {
		t.Errorf("служебные знаки остались: %q", got)
	}
	long := strings.Repeat("я", 40)
	if got := []rune(sheetName(long)); len(got) != 31 {
		t.Errorf("длина %d, ожидали 31", len(got))
	}
	if sheetName("") != "Лист1" {
		t.Error("пустое имя должно заменяться")
	}
}
