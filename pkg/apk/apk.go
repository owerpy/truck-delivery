// Package apk читает из файла Android-приложения то, что нужно для раздачи:
// имя пакета, версию, номер сборки и отпечаток сертификата подписи.
// Целость подписи не проверяется – это делает сам телефон при установке.
package apk

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"unicode/utf16"
)

type Info struct {
	Package string
	Version string
	Build   int
	CertSHA string // sha-256 сертификата, как в apksigner --print-certs
}

var ErrNotAPK = errors.New("не похоже на файл приложения Android")

const maxManifest = 4 << 20

func Read(r io.ReaderAt, size int64) (*Info, error) {
	z, err := zip.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotAPK, err)
	}
	for _, f := range z.File {
		if f.Name != "AndroidManifest.xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrNotAPK, err)
		}
		raw, err := io.ReadAll(io.LimitReader(rc, maxManifest+1))
		rc.Close()
		if err != nil || len(raw) > maxManifest {
			return nil, fmt.Errorf("%w: не читается манифест", ErrNotAPK)
		}
		info, err := manifest(raw)
		if err != nil {
			return nil, err
		}
		info.CertSHA = certSHA(r, size)
		return info, nil
	}
	return nil, fmt.Errorf("%w: нет манифеста", ErrNotAPK)
}

// buf – чтение с проверкой границ: испорченный файл даёт ошибку, а не панику.
type buf []byte

func (b buf) at(off, n int) (buf, bool) {
	if off < 0 || n < 0 || off > len(b) || n > len(b)-off {
		return nil, false
	}
	return b[off : off+n], true
}
func (b buf) u16(off int) int {
	if v, ok := b.at(off, 2); ok {
		return int(binary.LittleEndian.Uint16(v))
	}
	return 0
}
func (b buf) u32(off int) int {
	if v, ok := b.at(off, 4); ok {
		return int(binary.LittleEndian.Uint32(v))
	}
	return 0
}

const (
	chunkStrings = 0x0001
	chunkXML     = 0x0003
	chunkStart   = 0x0102
	typeString   = 0x03
)

// manifest разбирает двоичный XML: нужны атрибуты первого элемента <manifest>.
func manifest(raw []byte) (*Info, error) {
	b := buf(raw)
	bad := fmt.Errorf("%w: не читается манифест", ErrNotAPK)
	if b.u16(0) != chunkXML {
		return nil, bad
	}
	var str []string
	for off := b.u16(2); off < len(b); {
		size := b.u32(off + 4)
		c, ok := b.at(off, size)
		if !ok || size < 8 {
			return nil, bad
		}
		switch c.u16(0) {
		case chunkStrings:
			str = stringPool(c)
		case chunkStart:
			get := func(i int) string {
				if i >= 0 && i < len(str) {
					return str[i]
				}
				return ""
			}
			body := c.u16(2)
			if get(c.u32(body+4)) != "manifest" {
				return nil, bad
			}
			info := &Info{}
			first, step, n := body+c.u16(body+8), c.u16(body+10), c.u16(body+12)
			if step < 20 {
				return nil, bad
			}
			for i := 0; i < n; i++ {
				a, ok := c.at(first+i*step, 20)
				if !ok {
					return nil, bad
				}
				val := ""
				if a[15] == typeString {
					val = get(a.u32(16))
				}
				switch get(a.u32(4)) {
				case "package":
					info.Package = val
				case "versionName":
					info.Version = val
				case "versionCode":
					info.Build = a.u32(16)
				}
			}
			if info.Package == "" || info.Version == "" || info.Build <= 0 {
				return nil, bad
			}
			return info, nil
		}
		off += size
	}
	return nil, bad
}

func stringPool(c buf) []string {
	n, utf8, start := c.u32(8), c.u32(16)&(1<<8) != 0, c.u32(20)
	if n > len(c)/4 {
		return nil
	}
	out := make([]string, n)
	for i := range out {
		p := start + c.u32(28+i*4)
		if utf8 {
			// длина в символах, затем в байтах; старший бит – длина на двух байтах
			for k := 0; k < 2; k++ {
				v, ok := c.at(p, 1)
				if !ok {
					break
				}
				l := int(v[0])
				p++
				if l&0x80 != 0 {
					if v, ok = c.at(p, 1); !ok {
						break
					}
					l = (l&0x7f)<<8 | int(v[0])
					p++
				}
				if k == 1 {
					if s, ok := c.at(p, l); ok {
						out[i] = string(s)
					}
				}
			}
			continue
		}
		l := c.u16(p)
		p += 2
		if l&0x8000 != 0 {
			l = (l&0x7fff)<<16 | c.u16(p)
			p += 2
		}
		if s, ok := c.at(p, l*2); ok {
			u := make([]uint16, l)
			for j := range u {
				u[j] = uint16(s.u16(j * 2))
			}
			out[i] = string(utf16.Decode(u))
		}
	}
	return out
}

// part – следующий кусок с длиной впереди (так устроен блок подписи).
func (b buf) part() (head, tail buf, ok bool) {
	if len(b) < 4 {
		return nil, nil, false
	}
	n := b.u32(0)
	head, ok = b.at(4, n)
	if !ok {
		return nil, nil, false
	}
	return head, b[4+n:], true
}

// certSHA – отпечаток первого сертификата из блока подписи v2/v3; "" – не нашли.
func certSHA(r io.ReaderAt, size int64) string {
	// Конец оглавления zip: в последних 64 КБ, комментарий у APK обычно пустой.
	n := min(size, 65557)
	end := make(buf, n)
	if _, err := r.ReadAt(end, size-n); err != nil && err != io.EOF {
		return ""
	}
	i := bytes.LastIndex(end, []byte("PK\x05\x06"))
	if i < 0 {
		return ""
	}
	cd := int64(end.u32(i + 16))
	foot := make(buf, 24)
	if cd < 32 || cd > size {
		return ""
	}
	if _, err := r.ReadAt(foot, cd-24); err != nil || string(foot[8:]) != "APK Sig Block 42" {
		return ""
	}
	bs := int64(binary.LittleEndian.Uint64(foot))
	if bs < 24 || bs > 16<<20 || bs+8 > cd {
		return ""
	}
	block := make(buf, bs-24)
	if _, err := r.ReadAt(block, cd-bs); err != nil {
		return ""
	}
	for len(block) >= 12 {
		l := binary.LittleEndian.Uint64(block)
		if l < 4 || l > uint64(len(block)-8) {
			return ""
		}
		id, val := block.u32(8), block[12:8+l]
		block = block[8+l:]
		if id != 0x7109871a && id != 0xf05368c0 {
			continue
		}
		signers, _, _ := val.part()
		signer, _, _ := signers.part()
		signed, _, _ := signer.part()
		_, rest, _ := signed.part() // контрольные суммы
		certs, _, _ := rest.part()
		if cert, _, ok := certs.part(); ok && len(cert) > 0 {
			sum := sha256.Sum256(cert)
			return hex.EncodeToString(sum[:])
		}
	}
	return ""
}
