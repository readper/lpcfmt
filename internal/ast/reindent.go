package ast

import (
	"strings"
	"unicode"
)

// ReindentSize 是函式內每一層縮排的空格數。
const ReindentSize = 4

// ReindentBlockLines 把函式區塊的原始行重新縮排成 size 個空格一層。
//
// lines[0] 是從 "{" 開始的第一行（K&R 時它接在函式標頭後面，所以不動它的位置），
// 最後一行是對應的 "}"。除了行首空白（與行尾空白）之外，內容一個字元都不改。
//
// 縮排規則：
//   - 區塊內每層 size 個空格；"}" 對齊開啟它的那一行
//   - 括號 ( [ 與陣列/mapping 字面值 ({ ([ 內的續行，縮在開啟那行再一層，收尾對齊開啟那行
//   - 沒有括號的敘述續行（運算式、沒有大括號的 if/else/for/while 本體）多縮一層
//   - switch 內 case/default 縮一層，其下的敘述再縮一層
//   - 多行字串、區塊註解的後續行不重排（註解整段跟著第一行位移）
//   - 前置處理指令（#）一律放第 0 欄
//
// 遇到無法確定的情況（括號不平衡、字串或註解沒結束）回傳原內容與 false。
func ReindentBlockLines(lines []string, size int) ([]string, bool) {
	if len(lines) == 0 || size <= 0 {
		return lines, false
	}
	r := &reindenter{size: size}
	out, ok := r.run(lines)
	if !ok {
		return lines, false
	}
	return out, true
}

type reFrame struct {
	ch           rune // '{' '(' '['
	literal      bool // "({" 的 "{"：陣列字面值，不是程式區塊
	openerIndent int  // 開啟這個括號的那一行的縮排（空格數）
	caseMode     bool // 此 switch 區塊內已出現 case/default
}

func (f *reFrame) isBlock() bool { return f.ch == '{' && !f.literal }

type reindenter struct {
	size  int
	stack []reFrame

	// 跨行的詞法狀態
	inBlockComment bool
	commentDelta   int // 區塊註解後續行要位移的量
	inString       bool
	strQuote       rune

	// 敘述狀態
	inStmt      bool // 目前在一個還沒結束的敘述中
	stmtBase    int  // 該敘述第一行的縮排
	stmtControl bool // 該敘述以 if/else/for/while/... 開頭
	subNext     bool // 下一行是控制敘述（沒有大括號）的本體

	lastIndent int
	lastSig    rune
	bad        bool
}

var controlWords = map[string]bool{
	"if": true, "else": true, "for": true, "while": true,
	"foreach": true, "do": true, "switch": true,
}

func firstWord(s string) string {
	end := 0
	for end < len(s) && (s[end] == '_' || (s[end] >= 'a' && s[end] <= 'z') || (s[end] >= 'A' && s[end] <= 'Z') || (s[end] >= '0' && s[end] <= '9')) {
		end++
	}
	return s[:end]
}

func startsControl(s string) bool { return controlWords[firstWord(s)] }

func isLabel(s string) bool {
	w := firstWord(s)
	return w == "case" || w == "default"
}

// indentWidth 回傳行首空白的寬度（tab 算 4 欄）。
func indentWidth(line string) int {
	w := 0
	for _, c := range line {
		switch c {
		case ' ':
			w++
		case '\t':
			w += 4
		default:
			return w
		}
	}
	return w
}

func (r *reindenter) top() *reFrame {
	if len(r.stack) == 0 {
		return nil
	}
	return &r.stack[len(r.stack)-1]
}

// indentFor 算出一行（trimmed 為去掉行首空白後的內容）該有的縮排，不改變狀態。
func (r *reindenter) indentFor(trimmed string) int {
	t := r.top()
	if t == nil {
		return 0
	}
	switch trimmed[0] {
	case '}', ')', ']':
		return t.openerIndent
	}
	if !t.isBlock() {
		return t.openerIndent + r.size
	}
	if r.inStmt {
		if trimmed[0] == '{' {
			return r.stmtBase
		}
		return r.stmtBase + r.size
	}
	base := t.openerIndent + r.size
	if t.caseMode && !isLabel(trimmed) {
		base += r.size
	}
	return base
}

func (r *reindenter) run(lines []string) ([]string, bool) {
	out := make([]string, len(lines))
	for i, line := range lines {
		switch {
		case i == 0:
			// "{" 那行：位置由函式標頭決定，不動
			out[i] = line
			r.stack = nil
			r.scan(line, 0)
			r.finishLine(line, 0, false, false)
		case r.inString:
			// 多行字串的後續行：內容原樣
			out[i] = line
			r.scan(line, r.lastIndent)
			r.finishLine(line, r.lastIndent, false, false)
		case r.inBlockComment:
			out[i] = shiftLine(line, r.commentDelta)
			r.scan(line, r.lastIndent)
			if !r.inBlockComment {
				r.finishLine(line, r.lastIndent, false, false)
			}
		default:
			out[i] = r.codeLine(line)
		}
		if r.bad {
			return nil, false
		}
	}
	if len(r.stack) != 0 || r.inString || r.inBlockComment {
		return nil, false
	}
	return out, true
}

// shiftLine 把行首空白位移 delta 欄（最少 0），改用空格。
func shiftLine(line string, delta int) string {
	trimmed := strings.TrimLeft(line, " \t")
	if trimmed == "" {
		return ""
	}
	w := indentWidth(line) + delta
	if w < 0 {
		w = 0
	}
	return strings.Repeat(" ", w) + strings.TrimRight(trimmed, " \t")
}

func (r *reindenter) codeLine(line string) string {
	trimmed := strings.TrimLeft(line, " \t")
	if strings.TrimSpace(trimmed) == "" {
		return ""
	}
	// 前置處理指令：第 0 欄，不參與括號計算
	if trimmed[0] == '#' {
		return strings.TrimRight(trimmed, " \t")
	}

	indent := r.indentFor(trimmed)
	oldW := indentWidth(line)
	closerFirst := trimmed[0] == '}' || trimmed[0] == ')' || trimmed[0] == ']'
	commentOnly := isCommentOnly(trimmed)

	// 這行的敘述歸屬（註解行不影響敘述狀態）
	if !commentOnly && r.top() != nil && r.top().isBlock() && !closerFirst {
		switch {
		case !r.inStmt:
			r.stmtBase, r.stmtControl = indent, startsControl(trimmed)
		case r.subNext:
			r.stmtBase, r.stmtControl, r.subNext = indent, startsControl(trimmed), false
		}
	}

	// case / default：標記所在的 switch 區塊
	if !commentOnly && isLabel(trimmed) {
		if t := r.top(); t != nil && t.isBlock() {
			t.caseMode = true
		}
	}

	var poppedBlock bool
	var tail string
	if closerFirst {
		if t := r.top(); t != nil {
			poppedBlock = trimmed[0] == '}' && t.isBlock()
		}
		tail = strings.TrimLeft(strings.TrimLeft(trimmed, "}])"), " \t")
	}

	r.commentDelta = indent - oldW
	r.lastIndent = indent
	r.scan(trimmed, indent)

	if !commentOnly {
		if closerFirst && poppedBlock {
			// "} else if (x) {" 這種：收尾後同一行接著新的敘述
			r.stmtBase, r.stmtControl = indent, startsControl(tail)
			r.inStmt, r.subNext = false, false
		}
		r.finishLine(trimmed, indent, isLabel(trimmed), closerFirst)
	}

	res := strings.Repeat(" ", indent) + trimmed
	if r.inString {
		return res // 字串跨到下一行：行尾空白是內容的一部分
	}
	return strings.TrimRight(res, " \t")
}

// isCommentOnly 判斷這行除了註解以外沒有程式碼。
func isCommentOnly(trimmed string) bool {
	if strings.HasPrefix(trimmed, "//") {
		return true
	}
	if !strings.HasPrefix(trimmed, "/*") {
		return false
	}
	end := strings.Index(trimmed[2:], "*/")
	if end < 0 {
		return true // 跨行註解的第一行
	}
	rest := strings.TrimSpace(trimmed[2+end+2:])
	return rest == "" || strings.HasPrefix(rest, "//")
}

// finishLine 依這行最後一個有意義的字元，更新「敘述是否結束」。
func (r *reindenter) finishLine(line string, indent int, label, closerFirst bool) {
	t := r.top()
	if t == nil {
		return
	}
	if !t.isBlock() {
		r.inStmt = true
		return
	}
	switch {
	case r.lastSig == ';' || r.lastSig == '{' || r.lastSig == '}':
		r.inStmt, r.subNext = false, false
	case label && r.lastSig == ':':
		r.inStmt, r.subNext = false, false
	default:
		if r.lastSig == 0 {
			return // 只有註解的行
		}
		r.inStmt = true
		r.subNext = r.stmtControl
	}
}

// scan 掃過一行，維護括號堆疊與字串／註解狀態，並記下最後一個有意義的字元。
func (r *reindenter) scan(line string, indent int) {
	runes := []rune(line)
	n := len(runes)
	i := 0
	r.lastSig = 0
	for i < n && !r.bad {
		if r.inBlockComment {
			for i+1 < n && !(runes[i] == '*' && runes[i+1] == '/') {
				i++
			}
			if i+1 < n {
				i += 2
				r.inBlockComment = false
			} else {
				i = n
			}
			continue
		}
		if r.inString {
			for i < n {
				if runes[i] == '\\' {
					i += 2
					continue
				}
				if runes[i] == r.strQuote {
					r.inString = false
					r.lastSig = '"'
					i++
					break
				}
				i++
			}
			continue
		}
		c := runes[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == '/' && i+1 < n && runes[i+1] == '/':
			i = n
		case c == '/' && i+1 < n && runes[i+1] == '*':
			r.inBlockComment = true
			i += 2
		case c == '"':
			r.inString, r.strQuote = true, '"'
			i++
		case c == '\'':
			j := i + 1
			if j < n && runes[j] == '\\' {
				j += 2
			} else {
				j++
			}
			if j < n && runes[j] == '\'' {
				i = j + 1
				r.lastSig = '\''
			} else {
				i++
			}
		case c == '{' || c == '(' || c == '[':
			f := reFrame{ch: c, openerIndent: indent}
			if c == '{' && r.lastSig == '(' {
				f.literal = true
			}
			r.stack = append(r.stack, f)
			r.lastSig = c
			i++
		case c == '}' || c == ')' || c == ']':
			want := map[rune]rune{'}': '{', ')': '(', ']': '['}[c]
			if len(r.stack) == 0 || r.stack[len(r.stack)-1].ch != want {
				r.bad = true
				return
			}
			r.stack = r.stack[:len(r.stack)-1]
			r.lastSig = c
			i++
		default:
			if !unicode.IsSpace(c) {
				r.lastSig = c
			}
			i++
		}
	}
}
