package apk

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"testing"
	"unicode/utf16"
)

// axml собирает двоичный манифест так же, как это делает сборщик Android.
func axml(utf8 bool, version string, build uint32) []byte {
	le := binary.LittleEndian
	strs := []string{"package", "versionName", "versionCode", "manifest", "uz.truckdelivery", version}
	var data []byte
	var offs []byte
	for _, s := range strs {
		offs = le.AppendUint32(offs, uint32(len(data)))
		if utf8 {
			data = append(data, byte(len([]rune(s))), byte(len(s)))
			data = append(append(data, s...), 0)
			continue
		}
		u := utf16.Encode([]rune(s))
		data = le.AppendUint16(data, uint16(len(u)))
		for _, c := range u {
			data = le.AppendUint16(data, c)
		}
		data = le.AppendUint16(data, 0)
	}
	for len(data)%4 != 0 {
		data = append(data, 0)
	}
	chunk := func(typ, head uint16, body []byte) []byte {
		b := le.AppendUint16(nil, typ)
		b = le.AppendUint16(b, head)
		return append(le.AppendUint32(b, uint32(8+len(body))), body...)
	}
	flags := uint32(0)
	if utf8 {
		flags = 1 << 8
	}
	var p []byte
	for _, v := range []uint32{uint32(len(strs)), 0, flags, uint32(28 + len(offs)), 0} {
		p = le.AppendUint32(p, v)
	}
	pool := chunk(chunkStrings, 28, append(append(p, offs...), data...))
	var e []byte
	for _, v := range []uint32{1, 0xffffffff, 0xffffffff, 3} { // строка, комментарий, ns, имя
		e = le.AppendUint32(e, v)
	}
	for _, v := range []uint16{20, 20, 3, 0, 0, 0} {
		e = le.AppendUint16(e, v)
	}
	attr := func(name uint32, typ byte, val uint32) {
		e = le.AppendUint32(le.AppendUint32(le.AppendUint32(e, 0xffffffff), name), 0xffffffff)
		e = le.AppendUint32(append(le.AppendUint16(e, 8), 0, typ), val)
	}
	attr(2, 0x10, build)
	attr(1, typeString, 5)
	attr(0, typeString, 4)
	return chunk(chunkXML, 8, append(pool, chunk(chunkStart, 16, e)...))
}

func pack(name string, body []byte) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create(name)
	_, _ = w.Write(body)
	_ = z.Close()
	return b.Bytes()
}

func read(b []byte) (*Info, error) { return Read(bytes.NewReader(b), int64(len(b))) }

func TestRead(t *testing.T) {
	for _, utf8 := range []bool{true, false} {
		i, err := read(pack("AndroidManifest.xml", axml(utf8, "1.0.4", 6)))
		if err != nil || *i != (Info{Package: "uz.truckdelivery", Version: "1.0.4", Build: 6}) {
			t.Fatalf("utf8=%v: %+v %v", utf8, i, err)
		}
	}
	for name, b := range map[string][]byte{
		"пусто": nil, "картинка": []byte("\x89PNG...."), "другой архив": pack("word/document.xml", []byte("<x/>")),
		"текстовый манифест": pack("AndroidManifest.xml", []byte("<manifest/>")),
	} {
		if _, err := read(b); !errors.Is(err, ErrNotAPK) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Обрезанный или испорченный файл – ошибка, но не падение сервера.
func TestReadBroken(t *testing.T) {
	m := axml(true, "1.0.4", 6)
	for i := range m {
		_, _ = read(pack("AndroidManifest.xml", m[:i]))
		for _, v := range []byte{0, 0x7f, 0xff} {
			x := bytes.Clone(m)
			x[i] = v
			_, _ = read(pack("AndroidManifest.xml", x))
		}
	}
}

// APK_FILE=… go test ./pkg/apk – проверка на настоящем файле.
func TestReal(t *testing.T) {
	p := os.Getenv("APK_FILE")
	if p == "" {
		t.Skip("APK_FILE не задан")
	}
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	st, _ := f.Stat()
	i, err := Read(f, st.Size())
	t.Logf("%+v %v", i, err)
	if err != nil || i.CertSHA == "" {
		t.Fatal("не прочитали")
	}
}
