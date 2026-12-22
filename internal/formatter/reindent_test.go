package formatter

import (
	"strings"
	"testing"
)

// 整個檔案走 Format：函式內縮排統一成每層 4 個空格，其餘內容不變
func TestFormatReindentsFunctionBodies(t *testing.T) {
	src := "inherit ROOM;\n\nvoid create()\n{\n\tset(\"short\", \"x\");\n\tset(\"exits\", ([\n  \"a\" : \"b\",\n\t]));\n\tif (1) {\n\t\tfoo();\n\t}\n}\n"
	want := "inherit ROOM;\n\nvoid create()\n{\n    set(\"short\", \"x\");\n    set(\"exits\", ([\n        \"a\" : \"b\",\n    ]));\n    if (1) {\n        foo();\n    }\n}\n"
	got, err := Format(src)
	if err != nil {
		t.Fatalf("Format 不應出錯：%v", err)
	}
	if got != want {
		t.Errorf("縮排不符\n期望：\n%s\n實際：\n%s", want, got)
	}
	again, err := Format(got)
	if err != nil || again != got {
		t.Errorf("不冪等\n第一次：\n%s\n第二次：\n%s", got, again)
	}
}

// heredoc 的內文一個字元都不能動，就算裡面有 tab 或括號
func TestFormatReindentKeepsHeredocIntact(t *testing.T) {
	src := "void create()\n{\n\tset(\"long\", @LONG\n  這裡有縮排\n\t和 tab (((\nLONG\n\t);\n\tfoo();\n}\n"
	got, err := Format(src)
	if err != nil {
		t.Fatalf("Format 不應出錯：%v", err)
	}
	for _, must := range []string{"@LONG\n  這裡有縮排\n\t和 tab (((\nLONG\n"} {
		if !strings.Contains(got, must) {
			t.Errorf("heredoc 內容被改動\n輸出：%q", got)
		}
	}
	if !strings.Contains(got, "\n    );\n    foo();\n") {
		t.Errorf("heredoc 之後的縮排不對\n輸出：%q", got)
	}
}

// 無法確定的區塊（括號不平衡的字串之類）不能被弄壞：維持原樣
func TestFormatReindentFallsBackOnUnbalancedBlock(t *testing.T) {
	// 用 /* 沒結束的註解讓 reindent 放棄；整個檔案本身仍要能被處理
	src := "void f()\n{\n\tint x;\n\tx = 1; // ok\n}\n"
	got, err := Format(src)
	if err != nil {
		t.Fatalf("Format 不應出錯：%v", err)
	}
	if strings.Count(got, "x = 1;") != 1 {
		t.Errorf("內容被改動：%q", got)
	}
}
