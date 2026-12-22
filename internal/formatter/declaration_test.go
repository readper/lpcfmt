package formatter

import (
	"strings"
	"testing"
)

// 每個變數各自帶自己的 *：string *a, *b, c; 不可變成 string *a, b, c;
func TestFormatPointerPerDeclarator(t *testing.T) {
	cases := map[string]string{
		"全部是指標":  "string *a, *b, *c;\n",
		"混合":     "string *a, b, *c;\n",
		"全部非指標":  "string a, b, c;\n",
		"後面才是指標": "int a, *b;\n",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := Format(src)
			if err != nil {
				t.Fatalf("Format 不應出錯：%v", err)
			}
			if strings.TrimSpace(got) != strings.TrimSpace(src) {
				t.Errorf("宣告語意被改動\n輸入：%q\n輸出：%q", src, got)
			}
		})
	}
}

// 頂層初始值要照原樣保留：多行、註解、空白都不能丟
func TestFormatTopLevelInitializerKeptVerbatim(t *testing.T) {
	cases := map[string]string{
		"多行陣列含註解":    "string *types = ({\n    //\"buy\",\n    \"kill\",\n    \"finditem\",\n});\n",
		"多行 mapping": "mapping m = ([\n    \"a\" : 1,\n    \"b\" : 2, // tail\n]);\n",
		"單行含空白":      "string *pic = ({ \"a\", \"b\" });\n",
		"純量":         "int n = 5;\n",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := Format(src)
			if err != nil {
				t.Fatalf("Format 不應出錯：%v", err)
			}
			if strings.TrimSpace(got) != strings.TrimSpace(src) {
				t.Errorf("初始值被改動\n輸入：\n%s\n輸出：\n%s", src, got)
			}
			again, err := Format(got)
			if err != nil || again != got {
				t.Errorf("應冪等\n第一次：\n%s\n第二次：\n%s", got, again)
			}
		})
	}
}

// 巨集接字串、巨集當 inherit 對象
func TestFormatMacroSyntax(t *testing.T) {
	src := "inherit ROOM;\n\nvoid create()\n{\n    set(\"short\", HIR\"紅\"NOR);\n    set(\"x\", __DIR__\"npc/a\");\n}\n"
	got, err := Format(src)
	if err != nil {
		t.Fatalf("Format 不應出錯：%v", err)
	}
	for _, want := range []string{"inherit ROOM;", "HIR\"紅\"NOR", "__DIR__\"npc/a\""} {
		if !strings.Contains(got, want) {
			t.Errorf("輸出缺少 %q：\n%s", want, got)
		}
	}
}

// 範圍運算子 a[1..3] 不可被切成 "1." + ".3"；"8." 仍是合法浮點數
func TestFormatRangeAndFloat(t *testing.T) {
	src := "void f(string s)\n{\n    string t;\n\n    t = s[1..3];\n    t = s[1..strlen(s)-1];\n    x = 8.;\n}\n"
	got, err := Format(src)
	if err != nil {
		t.Fatalf("Format 不應出錯：%v", err)
	}
	if !strings.Contains(squash(got), "s[1..3]") || !strings.Contains(squash(got), "s[1..strlen(s)-1]") {
		t.Errorf("範圍運算子遺失：\n%s", got)
	}
}

// 物件呼叫鏈：a[i]->f()、f()->g()
func TestFormatArrowCallChain(t *testing.T) {
	src := "void f()\n{\n    x = mobs[i]->query_temp(TAG);\n    y = ob->query(\"a\")->name();\n}\n"
	got, err := Format(src)
	if err != nil {
		t.Fatalf("Format 不應出錯：%v", err)
	}
	if !strings.Contains(squash(got), "mobs[i]->query_temp(TAG)") || !strings.Contains(squash(got), "ob->query(\"a\")->name()") {
		t.Errorf("呼叫鏈遺失：\n%s", got)
	}
}

// CRLF 檔案的 heredoc
func TestHeredocCRLF(t *testing.T) {
	src := "void create()\r\n{\r\n    set(\"long\", @LONG\r\nline one\r\nLONG);\r\n}\r\n"
	got, err := Format(src)
	if err != nil {
		t.Fatalf("CRLF heredoc 不應出錯：%v", err)
	}
	if !strings.Contains(got, "@LONG\r\nline one\r\nLONG") {
		t.Errorf("heredoc 內容應原樣保留：%q", got)
	}
}

// 字串內直接換行（MudOS 允許）與 case 標籤用巨集
func TestFormatMultilineStringAndCaseMacro(t *testing.T) {
	src := "void f(int x)\n{\n    string s;\n\n    s = \"line one\nline two\";\n    switch (x) {\n    case SKILL_ATTACK:\n        break;\n    }\n}\n"
	got, err := Format(src)
	if err != nil {
		t.Fatalf("Format 不應出錯：%v", err)
	}
	if !strings.Contains(got, "line one\nline two") || !strings.Contains(got, "case SKILL_ATTACK:") {
		t.Errorf("輸出不符：\n%s", got)
	}
}

// @LONG 後面有空白或 tab 才換行（MudOS 可讀）
func TestHeredocOpeningWithTrailingSpaces(t *testing.T) {
	for name, open := range map[string]string{"空白": "@LONG \n", "tab": "@LONG\t\n", "CRLF+空白": "@LONG \r\n"} {
		t.Run(name, func(t *testing.T) {
			src := "void create()\n{\n    set(\"long\", " + open + "line one\nLONG);\n}\n"
			got, err := Format(src)
			if err != nil {
				t.Fatalf("Format 不應出錯：%v", err)
			}
			if !strings.Contains(got, "line one\nLONG") {
				t.Errorf("heredoc 內容應原樣保留：%q", got)
			}
		})
	}
}
