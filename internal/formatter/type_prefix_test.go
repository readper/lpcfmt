package formatter

import (
	"strings"
	"testing"
)

// 與函式定義同一行、位於型別之前的單獨識別字（array 或型別巨集）不能被吃掉。
func TestFormatKeepsIdentifierBeforeDefinitionOnSameLine(t *testing.T) {
	cases := map[string]string{
		"array_return":      "array get_word(int length)\n{\n    return 0;\n}\n",
		"array_pointer":     "array *k()\n{\n    return 0;\n}\n",
		"macro_type":        "STRING get_name()\n{\n    return \"x\";\n}\n",
		"macro_then_mod":    "STRING nomask get_name()\n{\n    return \"x\";\n}\n",
		"array_prototype":   "array proto(int a);\n",
		"macro_own_line":    "MY_MACRO\nvoid f()\n{\n    return;\n}\n",
		"plain":             "int f()\n{\n    return 1;\n}\n",
		"global_var_macro":  "STRING name;\n",
	}
	for name, src := range cases {
		got, err := Format(src)
		if err != nil {
			t.Errorf("%s: Format 出錯：%v", name, err)
			continue
		}
		if strings.Join(strings.Fields(got), "") != strings.Join(strings.Fields(src), "") {
			t.Errorf("%s: 內容（忽略空白）被改動\n原：%q\n後：%q", name, src, got)
		}
		again, _ := Format(got)
		if again != got {
			t.Errorf("%s: 不冪等\n第一次：%q\n第二次：%q", name, got, again)
		}
	}
}
