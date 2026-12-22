package formatter

import (
	"errors"
	"strings"
	"testing"
)

// squash 去掉所有空白，方便比對「語意相同、排版不同」的結果
func squash(s string) string {
	return strings.Join(strings.Fields(s), "")
}

func TestFormatGreaterThan(t *testing.T) {
	cases := map[string]string{
		"簡單比較":    "void f(int x)\n{\n    if (x > 70)\n        return;\n}\n",
		"函式回傳值比較": "void f()\n{\n    if (random(100) > 70)\n        return;\n}\n",
		"無空白":     "void f(int x)\n{\n    if (x>70)\n        return;\n}\n",
		"與 >= 並存": "void f(int x)\n{\n    if (x > 1 && x >= 2)\n        return;\n}\n",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := Format(src)
			if err != nil {
				t.Fatalf("Format 不應出錯：%v", err)
			}
			if !strings.Contains(squash(got), ">") {
				t.Errorf("輸出遺失 > 運算子：\n%s", got)
			}
			again, err := Format(got)
			if err != nil || again != got {
				t.Errorf("格式化結果應冪等\n第一次：\n%s\n第二次：\n%s (err=%v)", got, again, err)
			}
		})
	}
}

func TestFormatGreaterThanKeepsOperands(t *testing.T) {
	got, err := Format("void f(int x)\n{\n    if (x > 70)\n        return;\n}\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(squash(got), "if(x>70)") {
		t.Errorf("運算元不應遺失：\n%s", got)
	}
}

func TestHeredocClosingMarkerFollowedByParen(t *testing.T) {
	// 這份程式碼庫的主流寫法：結尾 marker 後面直接接 ");"
	variants := map[string]string{
		"LONG);":    "void create()\n{\n    set(\"long\", @LONG\nline one\nLONG);\n}\n",
		"LONG\\t);": "void create()\n{\n    set(\"long\", @LONG\nline one\nLONG\t);\n}\n",
		"LONG );":   "void create()\n{\n    set(\"long\", @LONG\nline one\nLONG );\n}\n",
	}
	for name, src := range variants {
		t.Run(name, func(t *testing.T) {
			got, err := Format(src)
			if err != nil {
				t.Fatalf("Format 不應出錯：%v", err)
			}
			if !strings.Contains(got, "@LONG\nline one\nLONG") {
				t.Errorf("heredoc 內容應原樣保留：\n%s", got)
			}
			if !strings.Contains(squash(got), "set(\"long\",@LONG") || !strings.Contains(squash(got), "LONG);") {
				t.Errorf("結尾的 ); 不應遺失：\n%s", got)
			}
		})
	}
}

func TestHeredocBodyLineStartingWithMarkerWord(t *testing.T) {
	// 內文某行以 LONG 開頭但後面接英數字（LONGER），不是結尾
	src := "void create()\n{\n    set(\"long\", @LONG\nLONGER line\nstill inside\nLONG);\n}\n"
	got, err := Format(src)
	if err != nil {
		t.Fatalf("Format 不應出錯：%v", err)
	}
	if !strings.Contains(got, "LONGER line\nstill inside\nLONG") {
		t.Errorf("內文不應被提早截斷：\n%s", got)
	}
}

func TestHeredocClosingMarkerOnOwnLineStillWorks(t *testing.T) {
	src := "void create()\n{\n    set(\"long\", @LONG\nline one\nLONG\n    );\n}\n"
	got, err := Format(src)
	if err != nil {
		t.Fatalf("Format 不應出錯：%v", err)
	}
	if !strings.Contains(got, "@LONG\nline one\nLONG") {
		t.Errorf("舊寫法應維持可用：\n%s", got)
	}
}

func TestHeredocIdempotent(t *testing.T) {
	src := "void create()\n{\n    set(\"long\", @LONG\nline one\nLONG);\n}\n"
	first, err := Format(src)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Format(first)
	if err != nil || second != first {
		t.Errorf("heredoc 格式化應冪等\n第一次：\n%s\n第二次：\n%s (err=%v)", first, second, err)
	}
}

func TestFormatSyntaxErrorIsReported(t *testing.T) {
	cases := map[string]string{
		"parser 錯誤":    "void f( { ;\n",
		"lexer 不認得的字元": "void f()\n{\n    int x = `;\n}\n",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := Format(src)
			if !errors.Is(err, ErrSyntax) {
				t.Fatalf("應回傳 ErrSyntax，實際 err=%v", err)
			}
			if got != src {
				t.Errorf("解析失敗時應原樣回傳原始碼，實際：%q", got)
			}
		})
	}
}

func TestFormatValidSourceHasNoError(t *testing.T) {
	if _, err := Format("void f()\n{\n    return;\n}\n"); err != nil {
		t.Errorf("合法程式碼不應出錯：%v", err)
	}
}
