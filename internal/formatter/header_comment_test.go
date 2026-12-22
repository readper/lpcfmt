package formatter

import (
	"strings"
	"testing"
)

// 函式標頭／原型宣告後面同一行的註解不能被丟掉。
// （歷史 bug：string f(string a)//註解 後面接 { 時，註解整個消失）
func TestFormatKeepsCommentAfterFunctionHeader(t *testing.T) {
	cases := map[string]struct {
		src     string
		mustHas []string
	}{
		"定義標頭後有 //": {
			"string f(string a)//把某牌去掉\n{\n    return a;\n}\n",
			[]string{"//把某牌去掉", "return a;"},
		},
		"定義標頭後有 // 且前有空格": {
			"int f() // 說明\n{\n    return 1;\n}\n",
			[]string{"// 說明"},
		},
		"定義標頭後有 /* */": {
			"string f(string a) /* 說明 */\n{\n    return a;\n}\n",
			[]string{"/* 說明 */"},
		},
		"原型宣告後有 //": {
			"string f(string a);//前置宣告\nint g;\n",
			[]string{"//前置宣告", "int g;"},
		},
		"原型宣告後有 /* */": {
			"int f(int a); /* 前置 */\nint g;\n",
			[]string{"/* 前置 */"},
		},
		"定義結尾 } 後有 //": {
			"void f()\n{\n    return;\n} // 結尾\nint g;\n",
			[]string{"// 結尾"},
		},
		"標頭後有 // 且大括號同行": {
			"void f() { // 開頭\n    return;\n}\n",
			[]string{"// 開頭"},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := Format(c.src)
			if err != nil {
				t.Fatalf("Format 不應出錯：%v", err)
			}
			for _, want := range c.mustHas {
				if !strings.Contains(got, want) {
					t.Errorf("遺失 %q\n輸入：%q\n輸出：%q", want, c.src, got)
				}
			}
		})
	}
}

// 註解保留後要冪等，且不能把註解搬到別處或重複
func TestFormatHeaderCommentIdempotentAndNotDuplicated(t *testing.T) {
	src := "string f(string a)//把某牌去掉\n{\n    return a;\n}\n\nint g(int x);//宣告\n"
	once, err := Format(src)
	if err != nil {
		t.Fatalf("Format 不應出錯：%v", err)
	}
	twice, err := Format(once)
	if err != nil {
		t.Fatalf("第二次 Format 不應出錯：%v", err)
	}
	if once != twice {
		t.Errorf("不冪等\n第一次：%q\n第二次：%q", once, twice)
	}
	for _, c := range []string{"//把某牌去掉", "//宣告"} {
		if n := strings.Count(once, c); n != 1 {
			t.Errorf("%q 應出現 1 次，實際 %d 次\n輸出：%q", c, n, once)
		}
	}
}

// 跨行或獨立成行的標頭註解也不能丟
func TestFormatKeepsMultilineAndOwnLineHeaderComments(t *testing.T) {
	cases := map[string]struct {
		src     string
		mustHas []string
	}{
		"定義標頭後跨行 /* */": {
			"void f() /* 第一行\n   第二行 */\n{\n    return;\n}\n",
			[]string{"/* 第一行", "第二行 */", "return;"},
		},
		"標頭與大括號之間獨立一行 //": {
			"void f()\n// 獨立註解\n{\n    return;\n}\n",
			[]string{"// 獨立註解"},
		},
		"標頭與大括號之間獨立多行 /* */": {
			"void f()\n/* 甲\n   乙 */\n{\n    return;\n}\n",
			[]string{"/* 甲", "乙 */"},
		},
		"原型後跨行 /* */": {
			"int f(int a); /* 前置\n   說明 */\nint g;\n",
			[]string{"/* 前置", "說明 */", "int g;"},
		},
		"標頭後 // 再接獨立註解": {
			"void f() // 甲\n// 乙\n{\n    return;\n}\n",
			[]string{"// 甲", "// 乙"},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := Format(c.src)
			if err != nil {
				t.Fatalf("Format 不應出錯：%v", err)
			}
			for _, want := range c.mustHas {
				if n := strings.Count(got, want); n != 1 {
					t.Errorf("%q 應出現 1 次，實際 %d 次\n輸入：%q\n輸出：%q", want, n, c.src, got)
				}
			}
			again, err := Format(got)
			if err != nil || again != got {
				t.Errorf("不冪等或再格式化出錯\n第一次：%q\n第二次：%q\nerr=%v", got, again, err)
			}
		})
	}
}

// 標頭和大括號之間若有註解以外的東西，不能被當成註解吞進去
func TestFormatHeaderCommentIgnoresNonComment(t *testing.T) {
	src := "void f() /* 說明 */ {\n    return;\n}\n"
	got, err := Format(src)
	if err != nil {
		t.Fatalf("Format 不應出錯：%v", err)
	}
	if !strings.Contains(got, "/* 說明 */") || strings.Count(got, "return;") != 1 {
		t.Errorf("K&R 同行註解行為被改動\n輸出：%q", got)
	}
}
