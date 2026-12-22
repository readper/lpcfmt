package formatter

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"
)

// 把 Big5 位元組直接組成原始檔，驗證 Format 後位元組不變、且真的有格式化。
func big5Src(parts ...[]byte) string { return string(bytes.Join(parts, nil)) }

// ETEN 擴充字元（F9xx 製表符號等）：cp950 認得、標準 Big5 解碼器不認得。
// 以前會變成 U+FFFD → 編不回去 → 整個檔案被靜默跳過。
func TestFormatKeepsETENCharsAndStillFormats(t *testing.T) {
	eten := []byte{0xF9, 0xF9, 0xF9, 0xFA, 0xF9, 0xFB} // ═ ║ ╒ 之類的製表符號
	src := big5Src(
		[]byte("void create()\n{\n\tset(\"art\", \""), eten, []byte("\");\n\tfoo();\n}\n"),
	)
	got, err := Format(src)
	if err != nil {
		t.Fatalf("Format 不應出錯：%v", err)
	}
	if !strings.Contains(got, string(eten)) {
		t.Errorf("ETEN 字元的位元組被改動\n輸出：% x", []byte(got))
	}
	if strings.Contains(got, "\t") {
		t.Errorf("檔案沒有被格式化（仍有 tab 縮排）\n輸出：%q", got)
	}
	if !strings.Contains(got, "    set(") {
		t.Errorf("縮排應為 4 空格\n輸出：%q", got)
	}
}

// 孤立的高位元組（雙位元組字被截斷）不能吃掉後面的引號或其他字元
func TestFormatKeepsLoneHighBytesWithoutEatingNeighbours(t *testing.T) {
	// 0xCA 後面緊接著 "：原本是被截斷的字。MudOS 逐位元組看，"仍然結束字串。
	src := big5Src(
		[]byte("void create()\n{\n\tx(HIW\""), []byte{0xCA}, []byte("\"BLU\""), []byte{0xA5}, []byte("\"NOR);\n}\n"),
	)
	got, err := Format(src)
	if err != nil {
		t.Fatalf("Format 不應出錯：%v", err)
	}
	want := []byte("HIW\"")
	want = append(want, 0xCA)
	want = append(want, []byte("\"BLU\"")...)
	want = append(want, 0xA5)
	want = append(want, []byte("\"NOR")...)
	if !strings.Contains(got, string(want)) {
		t.Errorf("孤立位元組或旁邊的引號被改動\n期望含：% x\n輸出：% x", want, []byte(got))
	}
}

// 0x80、0xFF 這類不是合法前導位元組的也要原樣回得來
func TestFormatKeepsInvalidLeadBytes(t *testing.T) {
	src := big5Src([]byte("void f()\n{\n\ts(\"a"), []byte{0x80}, []byte("b"), []byte{0xFF}, []byte("c\");\n}\n"))
	got, err := Format(src)
	if err != nil {
		t.Fatalf("Format 不應出錯：%v", err)
	}
	for _, b := range []byte{0x80, 0xFF} {
		if !strings.Contains(got, string([]byte{b})) {
			t.Errorf("位元組 %#x 遺失\n輸出：% x", b, []byte(got))
		}
	}
}

// 與一般字、「功\」額外反斜線、ETEN、孤立位元組混在一起也要完整還原
func TestBig5RoundTripMixed(t *testing.T) {
	raw := big5Src(
		[]byte("// "), []byte{0xA5, 0x5C, 0x5C}, // 功 + 額外 5C
		[]byte(" x "), []byte{0xF9, 0xF9}, // ETEN
		[]byte(" y "), []byte{0xCA}, []byte("\n"), // 孤立位元組
		[]byte{0xB3, 0xA3}, // 一般字
	)
	utf8s, was, err := decodeIfBig5([]byte(raw))
	if err != nil || !was {
		t.Fatalf("decode 失敗 was=%v err=%v", was, err)
	}
	rt := buildRoundTripMap([]byte(raw))
	back, err := encodeToBig5Canonical(utf8s, rt)
	if err != nil {
		t.Fatalf("編回 Big5 失敗：%v", err)
	}
	if string(back) != raw {
		t.Errorf("來回轉換後位元組不同\n原：% x\n後：% x", []byte(raw), back)
	}
}

// 編不回去時不能再靜默：要回報 ErrEncoding
func TestEncodeFailureIsReported(t *testing.T) {
	_, err := encodeToBig5Canonical("abc😀", map[rune][]byte{'中': {0xA4, 0xA4}})
	if err == nil {
		t.Fatalf("編不回去的字元應回傳錯誤")
	}
	if !errors.Is(err, ErrEncoding) {
		t.Errorf("錯誤應包含 ErrEncoding：%v", err)
	}
}

// 所有可能的 Big5 雙位元組、孤立位元組：解碼再編回，位元組必須完全相同。
func TestBig5EveryPairRoundTrips(t *testing.T) {
	check := func(raw []byte) {
		t.Helper()
		if utf8.Valid(raw) {
			return // 本來就是合法 UTF-8：整份當 UTF-8 處理，不走 Big5 路徑
		}
		s, _, err := decodeIfBig5(raw)
		if err != nil {
			t.Fatalf("% x 解碼失敗：%v", raw, err)
		}
		if strings.ContainsRune(s, '\uFFFD') {
			t.Fatalf("% x 解碼出 U+FFFD", raw)
		}
		back, err := encodeToBig5Canonical(s, nil)
		if err != nil {
			t.Fatalf("% x 編回失敗：%v", raw, err)
		}
		if !bytes.Equal(back, raw) {
			t.Fatalf("來回後不同：原 % x 後 % x", raw, back)
		}
	}
	for b1 := 0x81; b1 <= 0xFE; b1++ {
		for b2 := 0x20; b2 <= 0xFF; b2++ {
			// 前後放 ASCII，確認不會吃掉旁邊的字元
			check([]byte{'a', byte(b1), byte(b2), '"', 'b'})
		}
		check([]byte{byte(b1)}) // 檔尾孤立前導位元組
	}
	check([]byte{0x80, 0xFF, 'x', 0x80})
}

// Go 無法無損來回的雙位元組（cp950 擴充字的重複對應）也不能改變內容。
func TestFormatKeepsPairsGoCannotRoundTrip(t *testing.T) {
	for _, p := range [][]byte{{0xA1, 0xB2}, {0xA2, 0x60}, {0xA2, 0x7E}, {0xC8, 0x40}} {
		src := big5Src([]byte("void f()\n{\n\ts(\"x"), p, []byte("y\");\n}\n"))
		got, err := Format(src)
		if err != nil {
			t.Fatalf("% x：Format 出錯 %v", p, err)
		}
		if !strings.Contains(got, string(p)) {
			t.Errorf("% x 被改動：% x", p, []byte(got))
		}
	}
}
