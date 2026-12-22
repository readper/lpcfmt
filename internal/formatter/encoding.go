package formatter

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/transform"
)

// ErrEncoding 表示檔案無法在不損壞內容的情況下處理 Big5 編碼，此時 Format
// 會把原檔原樣交還並回傳這個錯誤，讓呼叫端知道檔案「沒有被格式化」，
// 而不是悄悄當成成功。
var ErrEncoding = errors.New("encoding")

// big5BackslashPlaceholder is a Unicode Private Use Area codepoint used to
// represent the extra 0x5C byte that fix_big5_escape.py inserts after Big5
// characters whose second byte equals 0x5C (e.g. 功 U+529F = [0xa5 0x5c],
// 蓋 = [0xbb 0x5c], 許 = [0xb3 0x5c]).
//
// During Big5→UTF-8 decoding the sequence [b1, 0x5C, 0x5C] is converted to
// [rune(功), big5BackslashPlaceholder].  The placeholder is a non-backslash
// non-ASCII codepoint, so the ANTLR grammar's SChar rule accepts it without
// error and the formatter passes it through unchanged.
//
// During UTF-8→Big5 re-encoding the placeholder is written back as a single
// 0x5C byte, reconstructing the original [b1, 0x5C, 0x5C] sequence.
//
// Choosing U+E001 (first Private Use Area slot after U+E000):
//   - Not encoded by any Big5 code-point, so it cannot appear in source files.
//   - Not a special character in the ANTLR grammar or in Go strings.
const big5BackslashPlaceholder = '\ue001'

// 位元組佔位字元：Go 的 Big5 解碼器無法「解碼後再編回相同位元組」的雙位元組
// （cp950 擴充字的重複對應、被截斷或損壞的位元組），以及孤立的高位元組
// （0x80、0xFF，或後面不是合法尾位元組的前導位元組），都不能當成一般字元處理，
// 否則編回去位元組會變、甚至吃掉旁邊的引號。改用 Plane 15 私用區的碼位原樣帶著：
//
//	U+F0000 + b          單一位元組
//	U+F0000 + (b1<<8|b2) 雙位元組（b1 >= 0x81，所以一定 > 0xFF，不會與單一位元組撞）
//
// 碼位完全由位元組決定，不需要任何對照表，編碼時反推即可。
const bytePlaceholderBase = 0xF0000

func isBytePlaceholder(r rune) bool {
	return r >= bytePlaceholderBase && r <= bytePlaceholderBase+0xFEFE
}

// big5PairTable[b1][b2] 為該雙位元組「解碼後再編碼仍是原本兩個位元組」時的字元，
// 否則為 0。只建一次。
var (
	big5PairOnce  sync.Once
	big5PairTable [256][256]rune
)

func buildBig5PairTable() {
	dec := traditionalchinese.Big5.NewDecoder()
	enc := traditionalchinese.Big5.NewEncoder()
	for b1 := 0x81; b1 <= 0xFE; b1++ {
		for b2 := 0x40; b2 <= 0xFE; b2++ {
			if !isBig5Trail(byte(b2)) {
				continue
			}
			pair := []byte{byte(b1), byte(b2)}
			d, _, err := transform.String(dec, string(pair))
			if err != nil || d == "" || strings.ContainsRune(d, '\uFFFD') {
				continue
			}
			if r, n := utf8.DecodeRuneInString(d); n == len(d) && r != utf8.RuneError {
				if e, _, err := transform.String(enc, d); err == nil && e == string(pair) {
					big5PairTable[b1][b2] = r
				}
			}
		}
	}
}

func isBig5Trail(b byte) bool { return (b >= 0x40 && b <= 0x7E) || (b >= 0xA1 && b <= 0xFE) }

// decodeIfBig5 converts Big5-encoded bytes to a UTF-8 string, 每個位元組都能
// 無損還原（見 encodeToBig5Canonical）：
//   - 正常的雙位元組字 → 對應的 Unicode 字元
//   - [b1, 0x5C, 0x5C]（fix_big5_escape.py 的額外反斜線）→ 字元 + big5BackslashPlaceholder
//   - 其他無法安全來回的位元組 → bytePlaceholderBase 系列私用區字元
//
// 這樣 ANTLR 永遠看不到 U+FFFD，也不會因為一個壞位元組吃掉旁邊的引號。
func decodeIfBig5(data []byte) (utf8str string, wasEncoded bool, err error) {
	if utf8.Valid(data) {
		return string(data), false, nil
	}
	big5PairOnce.Do(buildBig5PairTable)

	var buf strings.Builder
	buf.Grow(len(data) + len(data)/4)
	for i := 0; i < len(data); {
		b := data[i]
		if b < 0x80 {
			buf.WriteByte(b)
			i++
			continue
		}
		if b == 0x80 || b == 0xFF {
			buf.WriteRune(bytePlaceholderBase + rune(b))
			i++
			continue
		}
		// 0x81..0xFE：前導位元組
		if i+1 < len(data) && isBig5Trail(data[i+1]) {
			b2 := data[i+1]
			if r := big5PairTable[b][b2]; r != 0 {
				buf.WriteRune(r)
				i += 2
				if b2 == 0x5C && i < len(data) && data[i] == 0x5C {
					// fix_big5_escape.py 插入的額外 0x5C
					buf.WriteRune(big5BackslashPlaceholder)
					i++
				}
				continue
			}
			// 合法的前導＋尾位元組，但 Go 無法無損來回：兩個位元組一起原樣帶著
			buf.WriteRune(bytePlaceholderBase + rune(b)<<8 | rune(b2))
			i += 2
			continue
		}
		// 孤立的前導位元組（後面不是合法尾位元組，或已到檔尾）：只帶這一個，
		// 後面的字元（可能是引號）照常處理。
		buf.WriteRune(bytePlaceholderBase + rune(b))
		i++
	}
	return buf.String(), true, nil
}

// buildRoundTripMap 保留給舊呼叫端：記錄每個字元對應的原始雙位元組。
// 現在 decodeIfBig5 保證每個字元都能無損還原，所以編碼已不依賴它。
func buildRoundTripMap(data []byte) map[rune][]byte {
	m := make(map[rune][]byte)
	big5PairOnce.Do(buildBig5PairTable)
	for i := 0; i+1 < len(data); {
		b := data[i]
		if b >= 0x81 && b <= 0xFE && isBig5Trail(data[i+1]) {
			if r := big5PairTable[b][data[i+1]]; r != 0 {
				if _, ok := m[r]; !ok {
					m[r] = []byte{b, data[i+1]}
				}
			}
			i += 2
			continue
		}
		i++
	}
	return m
}

// encodeToBig5 converts a UTF-8 string back to Big5 bytes (no placeholders).
func encodeToBig5(src string) ([]byte, error) {
	encoded, _, err := transform.String(traditionalchinese.Big5.NewEncoder(), src)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrEncoding, err)
	}
	return []byte(encoded), nil
}

// encodeToBig5Canonical 把 decodeIfBig5 產生的字串編回 Big5：佔位字元還原成
// 原本的位元組，其餘字元交給標準編碼器。rtMap 已不需要（保留參數只為相容）。
// 任何無法編碼的字元都回傳 ErrEncoding，不會靜默放棄。
func encodeToBig5Canonical(src string, _ map[rune][]byte) ([]byte, error) {
	out := make([]byte, 0, len(src))
	enc := traditionalchinese.Big5.NewEncoder()
	for _, r := range src {
		switch {
		case r < 0x80:
			out = append(out, byte(r))
		case r == big5BackslashPlaceholder:
			out = append(out, 0x5C)
		case isBytePlaceholder(r):
			v := r - bytePlaceholderBase
			if v <= 0xFF {
				out = append(out, byte(v))
			} else {
				out = append(out, byte(v>>8), byte(v))
			}
		default:
			s, _, err := transform.String(enc, string(r))
			if err != nil {
				return nil, fmt.Errorf("%w: 無法編碼字元 %U: %v", ErrEncoding, r, err)
			}
			out = append(out, s...)
		}
	}
	return out, nil
}
