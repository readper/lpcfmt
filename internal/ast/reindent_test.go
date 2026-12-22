package ast

import (
	"strings"
	"testing"
)

// 把多行字串（以 \n 分隔）轉成 lines 餵給 ReindentBlockLines，結果再串回字串。
func reindent(t *testing.T, src string) (string, bool) {
	t.Helper()
	out, ok := ReindentBlockLines(strings.Split(src, "\n"), 4)
	return strings.Join(out, "\n"), ok
}

func TestReindentBlockLines(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"tab 變 4 空格",
			"{\n\tint x;\n\tx = 1;\n}",
			"{\n    int x;\n    x = 1;\n}"},
		{"混用 tab 與 2 空格",
			"{\n\tint x;\n  x = 1;\n        return x;\n}",
			"{\n    int x;\n    x = 1;\n    return x;\n}"},
		{"K&R 巢狀區塊",
			"{\n\tif (a) {\n\t\tfoo();\n\t} else {\n\t\tbar();\n\t}\n}",
			"{\n    if (a) {\n        foo();\n    } else {\n        bar();\n    }\n}"},
		{"Allman 大括號與控制敘述同層",
			"{\n  if (a)\n  {\n    foo();\n  }\n}",
			"{\n    if (a)\n    {\n        foo();\n    }\n}"},
		{"mapping 續行縮一層，結尾對齊開頭那行",
			"{\n\tset(\"exits\", ([ /* c */\n  \"a\" : \"b\",\n\t\"c\" : \"d\",\n]));\n}",
			"{\n    set(\"exits\", ([ /* c */\n        \"a\" : \"b\",\n        \"c\" : \"d\",\n    ]));\n}"},
		{"陣列字面值 ({ })",
			"{\n\tx = ({\n\t\t\"a\",\n  \"b\",\n\t});\n}",
			"{\n    x = ({\n        \"a\",\n        \"b\",\n    });\n}"},
		{"括號內多行參數",
			"{\n\twrite(\"a\" +\n\t\t\"b\" +\n   \"c\");\n}",
			"{\n    write(\"a\" +\n        \"b\" +\n        \"c\");\n}"},
		{"沒有括號的敘述續行",
			"{\n\tx = a +\n\tb;\n\ty = 1;\n}",
			"{\n    x = a +\n        b;\n    y = 1;\n}"},
		{"沒有大括號的 if / else",
			"{\n\tif (a)\n\tfoo();\n\telse\n\tbar();\n\tbaz();\n}",
			"{\n    if (a)\n        foo();\n    else\n        bar();\n    baz();\n}"},
		{"巢狀的無大括號控制敘述",
			"{\n\tif (a)\n\tfor (i = 0; i < 3; i++)\n\tfoo();\n\tbar();\n}",
			"{\n    if (a)\n        for (i = 0; i < 3; i++)\n            foo();\n    bar();\n}"},
		{"switch / case",
			"{\n\tswitch (x) {\n\tcase 1:\n\tfoo();\n\tbreak;\n\tdefault:\n\tbar();\n\t}\n\tbaz();\n}",
			"{\n    switch (x) {\n        case 1:\n            foo();\n            break;\n        default:\n            bar();\n    }\n    baz();\n}"},
		{"單行註解跟著下一行縮排",
			"{\n\t// 說明\n\tfoo();\n\t\t// 另一個\n\tbar();\n}",
			"{\n    // 說明\n    foo();\n    // 另一個\n    bar();\n}"},
		{"多行區塊註解：後續行跟著位移",
			"{\n\t/* 第一行\n\t * 第二行\n\t */\n\tfoo();\n}",
			"{\n    /* 第一行\n     * 第二行\n     */\n    foo();\n}"},
		{"多行字串內容原樣保留",
			"{\n\twrite(\"abc\n  def\n\tghi\");\n\tfoo();\n}",
			"{\n    write(\"abc\n  def\n\tghi\");\n    foo();\n}"},
		{"前置處理指令留在第 0 欄",
			"{\n\t#ifdef X\n\tfoo();\n\t#endif\n}",
			"{\n#ifdef X\n    foo();\n#endif\n}"},
		{"空行保持為空行（去掉行尾空白）",
			"{\n\tfoo();\n   \n\tbar();\n}",
			"{\n    foo();\n\n    bar();\n}"},
		{"字串裡的括號不影響縮排",
			"{\n\twrite(\"(((\");\n\tfoo();\n}",
			"{\n    write(\"(((\");\n    foo();\n}"},
		{"字元常值裡的括號不影響縮排",
			"{\n\tx = '(';\n\tfoo();\n}",
			"{\n    x = '(';\n    foo();\n}"},
		{"行尾註解裡的括號不影響縮排",
			"{\n\tfoo(); // (((\n\tbar();\n}",
			"{\n    foo(); // (((\n    bar();\n}"},
		{"else if 串接",
			"{\n  if (a) {\n  x();\n  } else if (b) {\n  y();\n  } else {\n  z();\n  }\n}",
			"{\n    if (a) {\n        x();\n    } else if (b) {\n        y();\n    } else {\n        z();\n    }\n}"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := reindent(t, c.in)
			if !ok {
				t.Fatalf("不應放棄重新縮排")
			}
			if got != c.want {
				t.Errorf("縮排不符\n輸入：\n%s\n期望：\n%s\n實際：\n%s", c.in, c.want, got)
			}
			again, ok := reindent(t, got)
			if !ok || again != got {
				t.Errorf("不冪等\n第一次：\n%s\n第二次：\n%s", got, again)
			}
		})
	}
}

// 括號不平衡、字串或註解沒結束時，不能亂改：回傳 ok=false 且內容原樣
func TestReindentBlockLinesBailsOutWhenUnbalanced(t *testing.T) {
	cases := map[string]string{
		"少一個右大括號": "{\n\tif (a) {\n\tfoo();\n}",
		"多一個右括號":  "{\n\tfoo());\n}",
		"註解沒結束":   "{\n\t/* abc\n\tfoo();\n}",
		"字串沒結束":   "{\n\tx = \"abc;\n\tfoo();\n}",
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			lines := strings.Split(in, "\n")
			out, ok := ReindentBlockLines(lines, 4)
			if ok {
				t.Errorf("應回報失敗")
			}
			if strings.Join(out, "\n") != in {
				t.Errorf("失敗時內容必須原樣\n輸入：%q\n輸出：%q", in, strings.Join(out, "\n"))
			}
		})
	}
}

// 縮排以外，內容一個字元都不能變
func TestReindentBlockLinesOnlyChangesLeadingWhitespace(t *testing.T) {
	in := "{\n\tint x;\n  if (a)\n\t\tx = ({ 1, 2 });\n\tset(\"k\", ([\n \"a\" : 1,\n]));\n}"
	out, _ := ReindentBlockLines(strings.Split(in, "\n"), 4)
	a, b := strings.Split(in, "\n"), out
	if len(a) != len(b) {
		t.Fatalf("行數改變：%d -> %d", len(a), len(b))
	}
	for i := range a {
		if strings.TrimLeft(a[i], " \t") != strings.TrimLeft(b[i], " \t") {
			t.Errorf("第 %d 行除了行首空白外也被改動\n原：%q\n新：%q", i+1, a[i], b[i])
		}
	}
}
