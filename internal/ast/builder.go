package ast

import (
	"strings"

	"github.com/antlr4-go/antlr/v4"
	"github.com/readper/lpcfmt/parser"
)

// Builder converts ANTLR parse tree to AST
type Builder struct {
	parser.BaselpcVisitor
	tokens   *antlr.CommonTokenStream
	srcLines []string // original source lines (1-indexed via srcLines[line-1])
}

// NewBuilder creates a new AST builder
func NewBuilder(tokens *antlr.CommonTokenStream, srcLines []string) *Builder {
	return &Builder{
		tokens:   tokens,
		srcLines: srcLines,
	}
}

// Build creates an AST from the parse tree
func (b *Builder) Build(tree parser.IProgramContext) *Program {
	result := b.Visit(tree)
	if prog, ok := result.(*Program); ok {
		return prog
	}
	return &Program{}
}

// VisitProgram builds the root Program node
func (b *Builder) VisitProgram(ctx *parser.ProgramContext) interface{} {
	prog := &Program{
		Definitions:       []Definition{},
		Comments:          []*Comment{},
		LeadingLines:      [][]string{},
		DefinitionRawLine: []string{},
	}

	prevStopLine := 0
	for _, defCtx := range ctx.AllDef() {
		result := b.Visit(defCtx)
		if result == nil {
			continue
		}
		d, ok := result.(Definition)
		if !ok {
			continue
		}

		startToken := defCtx.GetStart()
		stopToken := defCtx.GetStop()
		if startToken == nil || stopToken == nil {
			prog.LeadingLines = append(prog.LeadingLines, nil)
			prog.DefinitionRawLine = append(prog.DefinitionRawLine, "")
			prog.Definitions = append(prog.Definitions, d)
			continue
		}

		startLine := startToken.GetLine() // 1-based
		stopLine := stopToken.GetLine()   // 1-based
		// 原型宣告後面的跨行註解：它佔的行屬於這個 definition，不能再被當成下一個的前置行
		if fn, isFn := d.(*Function); isFn && fn.IsSemi {
			stopLine += strings.Count(fn.HeaderComment, "\n")
		}

		leading := b.gapLines(prevStopLine+1, startLine-1)
		prog.LeadingLines = append(prog.LeadingLines, leading)

		// 定義起點之前、同一行的單獨識別字（例如 `array get_word()`、`STRING f()` 的
		// array／型別巨集）會被剖析成獨立的 preprocessor_invoke，不屬於 def，
		// 也不在前置行裡，原本會被整個丟掉。併入定義的修飾詞以保留，順序不變。
		if prefix := b.sameLinePrefix(startToken); prefix != "" {
			switch n := d.(type) {
			case *Function:
				n.Modifiers = append([]string{prefix}, n.Modifiers...)
			case *Variable:
				n.Modifiers = append([]string{prefix}, n.Modifiers...)
			}
		}

		// For single-line non-Function definitions that contain inline comments,
		// store the raw source line so it is emitted verbatim (preserving inline comments).
		rawLine := ""
		if _, isFunc := d.(*Function); !isFunc && startLine == stopLine && len(b.srcLines) >= startLine {
			line := b.srcLines[startLine-1]
			if strings.Contains(line, "//") || strings.Contains(line, "/*") {
				rawLine = line
			}
		}
		prog.DefinitionRawLine = append(prog.DefinitionRawLine, rawLine)

		prog.Definitions = append(prog.Definitions, d)
		prevStopLine = stopLine
	}

	// Collect lines after the last definition (trailing preprocessor directives, etc.)
	prog.TrailingLines = b.gapLines(prevStopLine+1, len(b.srcLines))

	return prog
}

// sourceText 回傳語法節點在原始碼中的原樣文字（含空白、換行、註解）。
// 找不到來源行時退回 token 串接的 GetText()。
func (b *Builder) sourceText(ctx antlr.ParserRuleContext) string {
	start, stop := ctx.GetStart(), ctx.GetStop()
	if start == nil || stop == nil || len(b.srcLines) == 0 {
		return ctx.GetText()
	}
	sl, sc := start.GetLine(), start.GetColumn()
	el, ec := stop.GetLine(), stop.GetColumn()+len([]rune(stop.GetText()))
	if sl < 1 || el > len(b.srcLines) || sl > el {
		return ctx.GetText()
	}
	var sb strings.Builder
	for ln := sl; ln <= el; ln++ {
		line := []rune(b.srcLines[ln-1])
		from, to := 0, len(line)
		if ln == sl {
			from = sc
		}
		if ln == el {
			to = ec
		}
		if from > len(line) || to > len(line) || from > to {
			return ctx.GetText()
		}
		sb.WriteString(string(line[from:to]))
		if ln < el {
			sb.WriteString("\n")
		}
	}
	return sb.String()
}

// typeText 回傳型別的文字，token 之間保留一個空白。
// GetText() 會把 "class coordinate" 串成 "classcoordinate"，產生無法再解析的程式碼。
func (b *Builder) typeText(ctx antlr.ParserRuleContext) string {
	return strings.Join(strings.Fields(b.sourceText(ctx)), " ")
}

// sameLinePrefix 回傳 tok 所在行、tok 之前的文字（去頭尾空白）。含註解就視為不是
// 型別前綴而回傳空字串（避免把註解塞進修飾詞）。
func (b *Builder) sameLinePrefix(tok antlr.Token) string {
	ln := tok.GetLine()
	if ln < 1 || ln > len(b.srcLines) {
		return ""
	}
	line := []rune(b.srcLines[ln-1])
	col := tok.GetColumn()
	if col <= 0 || col > len(line) {
		return ""
	}
	prefix := strings.TrimSpace(string(line[:col]))
	if prefix == "" || strings.Contains(prefix, "//") || strings.Contains(prefix, "/*") || strings.Contains(prefix, "*/") {
		return ""
	}
	return prefix
}

// gapLines returns srcLines[startLine-1 : endLine] (1-based, inclusive),
// with leading blank lines removed (the previous definition's trailing newline covers them).
func (b *Builder) gapLines(startLine, endLine int) []string {
	if len(b.srcLines) == 0 || startLine > endLine {
		return nil
	}
	if startLine < 1 {
		startLine = 1
	}
	if endLine > len(b.srcLines) {
		endLine = len(b.srcLines)
	}
	if startLine > endLine {
		return nil
	}
	lines := make([]string, endLine-startLine+1)
	copy(lines, b.srcLines[startLine-1:endLine])

	// Strip leading blank lines — the previous definition's trailing newline covers them.
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	if len(lines) == 0 {
		return nil
	}
	return lines
}

// VisitDef dispatches to specific definition types
func (b *Builder) VisitDef(ctx *parser.DefContext) interface{} {
	if ctx.Function() != nil {
		return b.Visit(ctx.Function())
	} else if ctx.Var_() != nil {
		return b.Visit(ctx.Var_())
	} else if ctx.Inheritance() != nil {
		return b.Visit(ctx.Inheritance())
	} else if ctx.Type_decl() != nil {
		return b.Visit(ctx.Type_decl())
	} else if ctx.Modifier_change() != nil {
		return b.Visit(ctx.Modifier_change())
	}
	return nil
}

// VisitInheritance builds an Inheritance node
func (b *Builder) VisitInheritance(ctx *parser.InheritanceContext) interface{} {
	inherit := &Inheritance{
		Modifiers: []string{},
		Comments:  []*Comment{},
	}

	// Get modifiers
	if ctx.Type_modifier_list() != nil {
		for _, mod := range ctx.Type_modifier_list().AllL_TYPE_MODIFIER() {
			inherit.Modifiers = append(inherit.Modifiers, mod.GetText())
		}
	}

	// Get path
	if ctx.String_con1() != nil {
		inherit.Path = ctx.String_con1().GetText()
	} else if ctx.L_IDENTIFIER() != nil {
		// WF 以巨集當 inherit 對象，例如 inherit ROOM;
		inherit.Path = ctx.L_IDENTIFIER().GetText()
	}

	return inherit
}

// VisitVar builds a Variable node
func (b *Builder) VisitVar(ctx *parser.VarContext) interface{} {
	varNode := &Variable{
		Modifiers: []string{},
		Names:     []*VarName{},
		Comments:  []*Comment{},
	}

	// Get type information
	if ctx.Type_() != nil {
		typeCtx := ctx.Type_()

		// Modifiers
		if typeCtx.Type_modifier_list() != nil {
			for _, mod := range typeCtx.Type_modifier_list().AllL_TYPE_MODIFIER() {
				varNode.Modifiers = append(varNode.Modifiers, mod.GetText())
			}
		}

		// Type
		if typeCtx.Opt_basic_type() != nil {
			varNode.Type = b.typeText(typeCtx.Opt_basic_type())
		}
	}

	// Get variable names
	for _, nameCtx := range ctx.AllNew_name() {
		name := &VarName{
			Name: "",
		}

		// Check for pointer（每個變數各自判斷；string *a, b; 只有 a 是指標）
		if nameCtx.Optional_star() != nil && nameCtx.Optional_star().GetText() == "*" {
			varNode.IsPointer = true
			name.IsPointer = true
		}

		// Get name
		if nameCtx.Identifier() != nil {
			name.Name = nameCtx.Identifier().GetText()
		}

		// Get initialization value
		if nameCtx.L_ASSIGN() != nil && nameCtx.Expr0() != nil {
			// 照原始碼保留：GetText() 會把 token 直接串起來，丟掉空白、換行與註解
			name.Value = b.sourceText(nameCtx.Expr0())
		}

		varNode.Names = append(varNode.Names, name)
	}

	return varNode
}

// VisitFunction builds a Function node
func (b *Builder) VisitFunction(ctx *parser.FunctionContext) interface{} {
	fn := &Function{
		Modifiers: []string{},
		Arguments: []*Argument{},
		Comments:  []*Comment{},
	}

	// Get type information
	if ctx.Type_() != nil {
		typeCtx := ctx.Type_()

		// Modifiers
		if typeCtx.Type_modifier_list() != nil {
			for _, mod := range typeCtx.Type_modifier_list().AllL_TYPE_MODIFIER() {
				fn.Modifiers = append(fn.Modifiers, mod.GetText())
			}
		}

		// Return type
		if typeCtx.Opt_basic_type() != nil {
			fn.ReturnType = b.typeText(typeCtx.Opt_basic_type())
		}
	}

	// Check for pointer
	if ctx.Optional_star() != nil && ctx.Optional_star().GetText() == "*" {
		fn.IsPointer = true
	}

	// Get function name
	if ctx.Identifier() != nil {
		fn.Name = ctx.Identifier().GetText()
	}

	// Parse arguments by walking argument_list -> new_arg children so that
	// type and name are handled as separate tokens and spaced correctly.
	// Using GetText() on the whole Argument context concatenates all tokens
	// without whitespace (known ANTLR behaviour).
	if ctx.Argument() != nil && ctx.Argument().Argument_list() != nil {
		for _, newArg := range ctx.Argument().Argument_list().AllNew_arg() {
			arg := &Argument{}
			if newArg.Arg_type() != nil {
				arg.Type = b.typeText(newArg.Arg_type())
			}
			if newArg.Optional_star() != nil && newArg.Optional_star().GetText() == "*" {
				arg.IsPointer = true
			}
			if newArg.New_local_name() != nil {
				arg.Name = newArg.New_local_name().GetText()
			}
			fn.Arguments = append(fn.Arguments, arg)
		}
	}

	// Get body
	if ctx.Block_or_semi() != nil {
		if ctx.Block_or_semi().Block() != nil {
			blockCtx := ctx.Block_or_semi().Block()
			// Detect K&R brace style: { is on the same line as the function name.
			if ctx.Identifier() != nil && blockCtx.GetStart() != nil && ctx.Identifier().GetStart() != nil {
				fn.OpenBraceOnSameLine = blockCtx.GetStart().GetLine() == ctx.Identifier().GetStart().GetLine()
			}
			// ")" 到 "{" 之間若只有空白和註解（行尾、獨立一行、跨行、大括號同行都算），整段保留
			fn.HeaderComment = b.commentsBetween(b.closeParenToken(ctx), blockCtx.GetStart())
			if result := b.Visit(blockCtx); result != nil {
				if block, ok := result.(*Block); ok {
					fn.Body = block
				}
			}
		} else {
			// Just a semicolon
			fn.IsSemi = true
			// 原型宣告 ";" 後的行尾註解（可跨行）
			fn.HeaderComment = b.trailingComment(ctx.Block_or_semi().GetStop())
		}
	}

	return fn
}

// closeParenToken 回傳函式標頭最後一個 ")" token（block_or_semi 之前的那個）。
func (b *Builder) closeParenToken(ctx *parser.FunctionContext) antlr.Token {
	var last antlr.Token
	for _, child := range ctx.GetChildren() {
		if tn, ok := child.(antlr.TerminalNode); ok && tn.GetText() == ")" {
			last = tn.GetSymbol()
		}
	}
	return last
}

// skipSpaceAndComments 從 runes[i] 起略過空白與註解，回傳停下的位置。
// stopAtNewline 為 true 時遇到換行就停（用在行尾註解）。
// 回傳的 sawComment 表示中間有沒有略過任何註解；未結束的 /* 回傳 ok=false。
func skipSpaceAndComments(runes []rune, i int, stopAtNewline bool) (pos int, sawComment bool, ok bool) {
	for i < len(runes) {
		c := runes[i]
		switch {
		case c == '\n':
			if stopAtNewline {
				return i, sawComment, true
			}
			i++
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == '/' && i+1 < len(runes) && runes[i+1] == '/':
			sawComment = true
			for i < len(runes) && runes[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(runes) && runes[i+1] == '*':
			sawComment = true
			i += 2
			closed := false
			for i+1 < len(runes) {
				if runes[i] == '*' && runes[i+1] == '/' {
					i += 2
					closed = true
					break
				}
				i++
			}
			if !closed {
				return i, sawComment, false
			}
		default:
			return i, sawComment, true
		}
	}
	return i, sawComment, true
}

// trailingComment 回傳 tok（原型宣告的 ";"）後面的行尾註解，含它前面的空白、去掉行尾空白。
// 可以是 "//..."、同一行的 "/* */"，也可以是從這一行開始、跨到後面幾行的 "/* ... */"。
// 若註解後面同一行還有程式碼，就不是單純的行尾註解，回傳空字串。
func (b *Builder) trailingComment(tok antlr.Token) string {
	if tok == nil || tok.GetLine() < 1 || tok.GetLine() > len(b.srcLines) {
		return ""
	}
	// 從 tok 後面到檔尾，一起交給 skipSpaceAndComments（讓跨行註解能走完）
	first := []rune(b.srcLines[tok.GetLine()-1])
	from := tok.GetColumn() + len([]rune(tok.GetText()))
	if from > len(first) {
		return ""
	}
	var sb strings.Builder
	sb.WriteString(string(first[from:]))
	for ln := tok.GetLine() + 1; ln <= len(b.srcLines); ln++ {
		sb.WriteString("\n")
		sb.WriteString(b.srcLines[ln-1])
	}
	runes := []rune(sb.String())
	pos, saw, ok := skipSpaceAndComments(runes, 0, true)
	if !ok || !saw {
		return ""
	}
	// 註解走完後，同一行不能還有程式碼
	if pos < len(runes) && runes[pos] != '\n' {
		return ""
	}
	return strings.TrimRight(string(runes[:pos]), " \t\r\n")
}

// commentsBetween 回傳 from 到 to 兩個 token 之間的原文（去掉行尾空白）。
// 只有在中間只含空白和註解、而且至少有一個註解時才回傳，否則回傳空字串。
func (b *Builder) commentsBetween(from, to antlr.Token) string {
	if from == nil || to == nil || len(b.srcLines) == 0 {
		return ""
	}
	fl, tl := from.GetLine(), to.GetLine()
	if fl < 1 || tl > len(b.srcLines) || fl > tl {
		return ""
	}
	fc := from.GetColumn() + len([]rune(from.GetText()))
	tc := to.GetColumn()
	var sb strings.Builder
	for ln := fl; ln <= tl; ln++ {
		line := []rune(b.srcLines[ln-1])
		lo, hi := 0, len(line)
		if ln == fl {
			lo = fc
		}
		if ln == tl {
			hi = tc
		}
		if lo > len(line) || hi > len(line) || lo > hi {
			return ""
		}
		sb.WriteString(string(line[lo:hi]))
		if ln < tl {
			sb.WriteString("\n")
		}
	}
	text := sb.String()
	runes := []rune(text)
	pos, saw, ok := skipSpaceAndComments(runes, 0, false)
	if !ok || !saw || pos != len(runes) {
		return ""
	}
	return strings.TrimRight(text, " \t\r\n")
}

// VisitBlock builds a Block node
func (b *Builder) VisitBlock(ctx *parser.BlockContext) interface{} {
	block := &Block{
		LocalDecls: []*LocalDecl{},
		Statements: []Statement{},
	}

	// Preserve the original source lines so comments are not lost.
	startToken := ctx.GetStart()
	stopToken := ctx.GetStop()
	if len(b.srcLines) > 0 && startToken != nil && stopToken != nil {
		startLine := startToken.GetLine()   // 1-based
		startCol := startToken.GetColumn()  // 0-based column of `{`
		stopLine := stopToken.GetLine()     // 1-based
		if startLine >= 1 && stopLine <= len(b.srcLines) {
			raw := make([]string, stopLine-startLine+1)
			copy(raw, b.srcLines[startLine-1:stopLine])
			// When `{` is not at column 0, the source line also contains the function
			// signature before `{`. Trim so raw[0] starts at the `{` character.
			if startCol > 0 && len(raw) > 0 && startCol < len(b.srcLines[startLine-1]) {
				raw[0] = b.srcLines[startLine-1][startCol:]
			}
			block.RawLines = raw
		}
	}

	// Get local declarations (simplified)
	if ctx.Local_declarations() != nil {
		// TODO: Parse local declarations
	}

	// Get statements
	for _, stmtCtx := range ctx.AllStatement() {
		if result := b.Visit(stmtCtx); result != nil {
			if stmt, ok := result.(Statement); ok {
				block.Statements = append(block.Statements, stmt)
			}
		}
	}

	return block
}

// VisitStatement builds a Statement node
func (b *Builder) VisitStatement(ctx *parser.StatementContext) interface{} {
	// Expression statement
	if ctx.Comma_expr() != nil {
		return &ExprStatement{
			Expression: ctx.Comma_expr().GetText(),
		}
	}

	// Return statement
	if ctx.Return_stmt() != nil {
		if result := b.Visit(ctx.Return_stmt()); result != nil {
			return result
		}
	}

	// If statement
	if ctx.Cond() != nil {
		if result := b.Visit(ctx.Cond()); result != nil {
			return result
		}
	}

	// While statement
	if ctx.While_stmt() != nil {
		if result := b.Visit(ctx.While_stmt()); result != nil {
			return result
		}
	}

	// Do-while statement
	if ctx.Do_stmt() != nil {
		if result := b.Visit(ctx.Do_stmt()); result != nil {
			return result
		}
	}

	// Switch statement
	if ctx.Switch_stmt() != nil {
		if result := b.Visit(ctx.Switch_stmt()); result != nil {
			return result
		}
	}

	// Declaration block (for, foreach, or block)
	if ctx.Decl_block() != nil {
		if result := b.Visit(ctx.Decl_block()); result != nil {
			return result
		}
	}

	// Break
	if ctx.L_BREAK() != nil {
		return &BreakStatement{}
	}

	// Continue
	if ctx.L_CONTINUE() != nil {
		return &ContinueStatement{}
	}

	return nil
}

// VisitDecl_block handles for, foreach, or block
func (b *Builder) VisitDecl_block(ctx *parser.Decl_blockContext) interface{} {
	if ctx.Block() != nil {
		if result := b.Visit(ctx.Block()); result != nil {
			if block, ok := result.(*Block); ok {
				return &BlockStatement{Block: block}
			}
		}
	} else if ctx.For_stmt() != nil {
		return b.Visit(ctx.For_stmt())
	} else if ctx.Foreach() != nil {
		return b.Visit(ctx.Foreach())
	}
	return nil
}

// VisitReturn_stmt builds a ReturnStatement
func (b *Builder) VisitReturn_stmt(ctx *parser.Return_stmtContext) interface{} {
	ret := &ReturnStatement{}
	if ctx.Comma_expr() != nil {
		ret.Value = ctx.Comma_expr().GetText()
	}
	return ret
}

// VisitCond builds an IfStatement
func (b *Builder) VisitCond(ctx *parser.CondContext) interface{} {
	ifStmt := &IfStatement{}

	if ctx.Comma_expr() != nil {
		ifStmt.Condition = ctx.Comma_expr().GetText()
	}

	if ctx.Statement() != nil {
		if result := b.Visit(ctx.Statement()); result != nil {
			if stmt, ok := result.(Statement); ok {
				ifStmt.ThenBlock = stmt
			}
		}
	}

	// Else part
	if ctx.Optional_else_part() != nil && ctx.Optional_else_part().Statement() != nil {
		if result := b.Visit(ctx.Optional_else_part().Statement()); result != nil {
			if stmt, ok := result.(Statement); ok {
				ifStmt.ElseBlock = stmt
			}
		}
	}

	return ifStmt
}

// VisitWhile_stmt builds a WhileStatement
func (b *Builder) VisitWhile_stmt(ctx *parser.While_stmtContext) interface{} {
	whileStmt := &WhileStatement{}

	if ctx.Comma_expr() != nil {
		whileStmt.Condition = ctx.Comma_expr().GetText()
	}

	if ctx.Statement() != nil {
		if result := b.Visit(ctx.Statement()); result != nil {
			if stmt, ok := result.(Statement); ok {
				whileStmt.Body = stmt
			}
		}
	}

	return whileStmt
}

// VisitFor_stmt builds a ForStatement
func (b *Builder) VisitFor_stmt(ctx *parser.For_stmtContext) interface{} {
	forStmt := &ForStatement{}

	if ctx.First_for_expr() != nil {
		forStmt.Init = ctx.First_for_expr().GetText()
	}

	exprs := ctx.AllFor_expr()
	if len(exprs) > 0 {
		forStmt.Condition = exprs[0].GetText()
	}
	if len(exprs) > 1 {
		forStmt.Increment = exprs[1].GetText()
	}

	if ctx.Statement() != nil {
		if result := b.Visit(ctx.Statement()); result != nil {
			if stmt, ok := result.(Statement); ok {
				forStmt.Body = stmt
			}
		}
	}

	return forStmt
}

// VisitType_decl builds a TypeDecl node
func (b *Builder) VisitType_decl(ctx *parser.Type_declContext) interface{} {
	typeDecl := &TypeDecl{
		Modifiers: []string{},
		Fields:    []*Field{},
		Comments:  []*Comment{},
	}

	// Get modifiers
	if ctx.Type_modifier_list() != nil {
		for _, mod := range ctx.Type_modifier_list().AllL_TYPE_MODIFIER() {
			typeDecl.Modifiers = append(typeDecl.Modifiers, mod.GetText())
		}
	}

	// Get name
	if ctx.Identifier() != nil {
		typeDecl.Name = ctx.Identifier().GetText()
	}

	// Parse fields by walking children
	// Grammar: type_modifier_list L_CLASS identifier '{' ( basic_type ( member_name ',' )* member_name ';' )* '}'
	// We need to pair each basic_type with its member_names
	children := ctx.GetChildren()
	var currentType string
	for _, child := range children {
		if basicTypeCtx, ok := child.(parser.IBasic_typeContext); ok {
			currentType = b.typeText(basicTypeCtx)
		} else if memberNameCtx, ok := child.(parser.IMember_nameContext); ok {
			field := &Field{
				Type:      currentType,
				IsPointer: false,
				Name:      "",
			}
			// Check for pointer
			if memberNameCtx.Optional_star() != nil && memberNameCtx.Optional_star().GetText() == "*" {
				field.IsPointer = true
			}
			// Get name
			if memberNameCtx.Identifier() != nil {
				field.Name = memberNameCtx.Identifier().GetText()
			}
			typeDecl.Fields = append(typeDecl.Fields, field)
		}
	}

	return typeDecl
}

// VisitModifier_change builds a ModifierChange node
func (b *Builder) VisitModifier_change(ctx *parser.Modifier_changeContext) interface{} {
	modChange := &ModifierChange{
		Modifiers: []string{},
	}

	if ctx.Type_modifier_list() != nil {
		for _, mod := range ctx.Type_modifier_list().AllL_TYPE_MODIFIER() {
			modChange.Modifiers = append(modChange.Modifiers, mod.GetText())
		}
	}

	return modChange
}

// Visit dispatches to the appropriate visitor method
func (b *Builder) Visit(tree antlr.ParseTree) interface{} {
	if tree == nil {
		return nil
	}
	return tree.Accept(b)
}

// VisitChildren is the default implementation
func (b *Builder) VisitChildren(node antlr.RuleNode) interface{} {
	return nil
}
