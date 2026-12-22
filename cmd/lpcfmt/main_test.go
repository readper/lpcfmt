package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/readper/lpcfmt/internal/formatter"
)

func writeTemp(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return p
}

// 語法錯誤的檔案：回傳 ErrSyntax，且 -w 不得改動檔案
func TestProcessFileSyntaxErrorLeavesFileAlone(t *testing.T) {
	bad := "void f( { ;\n"
	p := writeTemp(t, "bad.c", bad)
	old := *writeFlag
	*writeFlag = true
	t.Cleanup(func() { *writeFlag = old })

	err := processFile(p)
	if !errors.Is(err, formatter.ErrSyntax) {
		t.Fatalf("應回傳 ErrSyntax，實際 err=%v", err)
	}
	got, _ := os.ReadFile(p)
	if string(got) != bad {
		t.Errorf("-w 不應改動無法解析的檔案，實際：%q", got)
	}
}

// 目錄模式：一個檔案解析失敗不應中斷其他檔案，但整體要回報失敗
func TestProcessDirectoryContinuesAfterSyntaxError(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a_bad.c"), []byte("void f( { ;\n"), 0644)
	good := "void f(){return;}\n"
	os.WriteFile(filepath.Join(dir, "b_good.c"), []byte(good), 0644)

	old := *writeFlag
	*writeFlag = true
	t.Cleanup(func() { *writeFlag = old })
	syntaxFailures = 0

	if err := processDirectory(dir); err != nil {
		t.Fatalf("目錄處理不應因語法錯誤中斷：%v", err)
	}
	if syntaxFailures != 1 {
		t.Errorf("應記錄 1 個解析失敗，實際 %d", syntaxFailures)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "b_good.c"))
	if string(got) == good {
		t.Errorf("b_good.c 應在 a_bad.c 失敗後仍被格式化")
	}
}
