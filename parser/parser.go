package parser

import (
	"regexp"
	"strings"
)

// ── Preprocessor (LaTeX) ────────────────────────────────────────────────────
// Mirrors Swift LaTexPreProcessorImpl.

var (
	// LaTeX syntax filters (matching Swift filteringUnsupportedSyntaxes)
	reBoxed     = regexp.MustCompile(`\\boxed\s*\{`)
	reDfrac     = regexp.MustCompile(`\\dfrac`)
	reTfrac     = regexp.MustCompile(`\\tfrac`)
	rePrime     = regexp.MustCompile(`'`)
	reOverright = regexp.MustCompile(`\\overrightarrow`)
	reImplies   = regexp.MustCompile(`\\implies`)
	reHarpoons  = regexp.MustCompile(`\\rightleftharpoons`)
	reDots      = regexp.MustCompile(`\\dots`)
	reBracketSz = regexp.MustCompile(`\\(?:big|Big|bigg|Bigg)[lr]?`)
)

// preprocessLaTeX converts LaTeX math into fenced code blocks (block math) and
// inline code spans (inline math).
//
// Fenced code blocks and inline code spans are copied through verbatim, so a
// `$x$` that happens to live inside code is never rewritten. Escaped `\$` is
// also left alone.
func preprocessLaTeX(src string) string {
	lines := strings.Split(src, "\n")
	out := make([]string, 0, len(lines))

	for i := 0; i < len(lines); {
		line := lines[i]

		// Copy fenced code blocks through untouched.
		if fenceCh, fenceLen, ok := fenceMarker(line); ok {
			out = append(out, line)
			i++
			for i < len(lines) {
				cur := lines[i]
				out = append(out, cur)
				i++
				if isFenceClose(cur, fenceCh, fenceLen) {
					break
				}
			}
			continue
		}

		// Block math must be the only thing on its line(s), matching the
		// previous regex behavior while still skipping code fences.
		if code, end, ok := blockMathSpan(lines, i); ok {
			out = append(out, "```blockmath")
			out = append(out, strings.TrimSpace(filterLatexSyntax(code)))
			out = append(out, "```")
			i = end + 1
			continue
		}

		out = append(out, preprocessInlineMath(line))
		i++
	}
	return strings.Join(out, "\n")
}

// fenceMarker reports whether line opens a ``` or ~~~ fence.
func fenceMarker(line string) (byte, int, bool) {
	trimmed := strings.TrimLeft(line, " \t")
	if len(trimmed) < 3 {
		return 0, 0, false
	}
	ch := trimmed[0]
	if ch != '`' && ch != '~' {
		return 0, 0, false
	}
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, false
	}
	return ch, n, true
}

// isFenceClose reports whether line closes a fence opened with ch repeated minLen times.
func isFenceClose(line string, ch byte, minLen int) bool {
	trimmed := strings.TrimLeft(line, " \t")
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	return n >= minLen && strings.TrimSpace(trimmed[n:]) == ""
}

// blockMathSpan detects a $$...$$ or \[...\] block starting at lines[start] and
// returns its inner text and the index of the closing line.
func blockMathSpan(lines []string, start int) (string, int, bool) {
	trimmed := strings.TrimSpace(lines[start])
	var closer string
	switch {
	case strings.HasPrefix(trimmed, "$$"):
		closer = "$$"
	case strings.HasPrefix(trimmed, `\[`):
		closer = `\]`
	default:
		return "", 0, false
	}

	rest := trimmed[2:]
	if idx := strings.Index(rest, closer); idx >= 0 {
		if strings.TrimSpace(rest[idx+2:]) != "" {
			return "", 0, false
		}
		return rest[:idx], start, true
	}

	parts := []string{rest}
	for j := start + 1; j < len(lines); j++ {
		// Never let a math block swallow a code fence.
		if _, _, ok := fenceMarker(lines[j]); ok {
			return "", 0, false
		}
		if idx := strings.Index(lines[j], closer); idx >= 0 {
			if strings.TrimSpace(lines[j][idx+2:]) != "" {
				return "", 0, false
			}
			parts = append(parts, lines[j][:idx])
			return strings.Join(parts, "\n"), j, true
		}
		parts = append(parts, lines[j])
	}
	return "", 0, false
}

// preprocessInlineMath rewrites $...$ and \(...\) outside of code spans.
func preprocessInlineMath(s string) string {
	var out strings.Builder
	for i := 0; i < len(s); {
		// Copy inline code spans verbatim.
		if s[i] == '`' {
			run := 0
			for i+run < len(s) && s[i+run] == '`' {
				run++
			}
			if end := findCodeSpanEnd(s, i+run, run); end >= 0 {
				out.WriteString(s[i:end])
				i = end
			} else {
				out.WriteString(s[i : i+run])
				i += run
			}
			continue
		}

		// \( ... \)
		if s[i] == '\\' && i+1 < len(s) && s[i+1] == '(' {
			if end := strings.Index(s[i+2:], `\)`); end >= 0 {
				end += i + 4
				out.WriteString("`" + filterLatexSyntax(s[i:end]) + "`")
				i = end
				continue
			}
			out.WriteString(s[i : i+2])
			i += 2
			continue
		}

		// Escaped characters (including \$) stay as-is for the inline parser.
		if s[i] == '\\' && i+1 < len(s) {
			out.WriteString(s[i : i+2])
			i += 2
			continue
		}

		if s[i] == '$' {
			if j := strings.IndexByte(s[i+1:], '$'); j > 0 {
				inner := s[i+1 : i+1+j]
				if looksLikeInlineMath(inner) {
					out.WriteString("`$" + filterLatexSyntax(inner) + "$`")
					i += 1 + j + 1
					continue
				}
			}
			out.WriteByte('$')
			i++
			continue
		}

		out.WriteByte(s[i])
		i++
	}
	return out.String()
}

// findCodeSpanEnd returns the index just past the closing run of n backticks,
// or -1 when the span is not closed.
func findCodeSpanEnd(s string, from, n int) int {
	for i := from; i < len(s); {
		if s[i] != '`' {
			i++
			continue
		}
		run := 0
		for i+run < len(s) && s[i+run] == '`' {
			run++
		}
		if run == n {
			return i + run
		}
		i += run
	}
	return -1
}

// looksLikeInlineMath rejects currency-like pairs such as "$5 and $" while
// accepting real math (no leading/trailing spaces, no nested delimiters).
func looksLikeInlineMath(inner string) bool {
	if inner == "" || strings.TrimSpace(inner) != inner {
		return false
	}
	return !strings.ContainsAny(inner, "`$")
}

func filterLatexSyntax(s string) string {
	s = reBoxed.ReplaceAllString(s, "{")
	s = reDfrac.ReplaceAllString(s, `\frac`)
	s = reTfrac.ReplaceAllString(s, `\frac`)
	s = rePrime.ReplaceAllString(s, `\prime`)
	s = reOverright.ReplaceAllString(s, `\vec`)
	s = reImplies.ReplaceAllString(s, `\Rightarrow`)
	s = reHarpoons.ReplaceAllString(s, `\Leftrightarrow`)
	s = reDots.ReplaceAllString(s, `\ldots`)
	s = reBracketSz.ReplaceAllString(s, "")
	return s
}

// ── Speculative Rewriting (mirrors Swift PartialEmphasisRewriter) ────────────

// rewriteSpeculative applies both emphasis and table speculative rewriting.
func rewriteSpeculative(doc *Node) {
	rewriteSpeculativeEmphasis(doc)
	rewriteSpeculativeTable(doc)
}

// rewriteSpeculativeEmphasis closes emphasis that is still open at the end of a
// streamed document, so partially streamed `**bold` renders bold instead of
// flickering between literals and formatted text.
//
// The inline parser emits an unmatched but *valid* opening delimiter as its own
// text node marked with OpenDelimiter. This walk wraps everything after such a
// marker in the rightmost inline container. A delimiter that could not open
// emphasis (for example a trailing literal `*`) is left alone.
func rewriteSpeculativeEmphasis(doc *Node) {
	container := findRightmostInlineContainer(doc)
	if container == nil {
		return
	}
	for {
		idx := -1
		for i := len(container.Children) - 2; i >= 0; i-- {
			child := container.Children[i]
			if child.Type != NodeText || !child.OpenDelimiter || delimiterWidth(child.Text) == 0 {
				continue
			}
			if !hasInlineContent(container.Children[i+1:]) {
				continue
			}
			idx = i
			break
		}
		if idx < 0 {
			return
		}
		wrapTrailingInline(container, idx)
	}
}

func findRightmostInlineContainer(n *Node) *Node {
	leaf := n.RightmostDescendant()
	for p := leaf; p != nil; p = p.Parent {
		switch p.Type {
		case NodeParagraph, NodeHeading, NodeTableCell:
			return p
		}
	}
	return nil
}

func delimiterWidth(s string) int {
	switch s {
	case "*", "_":
		return 1
	case "**", "__":
		return 2
	}
	return 0
}

func hasInlineContent(nodes []*Node) bool {
	for _, n := range nodes {
		if strings.TrimSpace(n.TextContent()) != "" {
			return true
		}
	}
	return false
}

func wrapTrailingInline(parent *Node, idx int) {
	delim := parent.Children[idx]
	node := NewNode(NodeEmphasis)
	if delimiterWidth(delim.Text) == 2 {
		node = NewNode(NodeStrong)
	}
	for _, child := range parent.Children[idx+1:] {
		node.Append(child)
	}
	parent.Children = append(parent.Children[:idx], node)
	node.Parent = parent
}

// rewriteSpeculativeTable detects half-formed tables in paragraphs and removes them.
// Mirrors Swift PartialTableRewriter + PartialTableScanner.
func rewriteSpeculativeTable(doc *Node) {
	// Find the rightmost paragraph
	para := findRightmostParagraph(doc)
	if para == nil {
		return
	}
	// Check if paragraph content looks like a partial table
	text := para.TextContent()
	if isPartialTable(text) {
		// Empty the paragraph's children so nothing renders
		para.Children = nil
	}
}

func findRightmostParagraph(n *Node) *Node {
	leaf := n.RightmostDescendant()
	// Walk up to find the enclosing Paragraph
	p := leaf
	for p != nil {
		if p.Type == NodeParagraph {
			return p
		}
		p = p.Parent
	}
	return nil
}

func isPartialTable(text string) bool {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) == 0 {
		return false
	}
	// Single line starting with | could be a table header in progress
	if len(lines) == 1 {
		trimmed := strings.TrimSpace(lines[0])
		return len(trimmed) > 1 && trimmed[0] == '|' && !strings.Contains(trimmed, "\n")
	}
	// Two lines: header + partial separator
	if len(lines) == 2 {
		first := strings.TrimSpace(lines[0])
		second := strings.TrimSpace(lines[1])
		if len(first) > 0 && first[0] == '|' {
			// Second line should look like a separator in progress
			if len(second) > 0 && (second[0] == '|' || second[0] == '-' || second[0] == ':') {
				return true
			}
		}
	}
	return false
}

// ── Public API ──────────────────────────────────────────────────────────────

// ParseOption controls parsing behavior.
//
// Example:
//
//	opt := parser.DefaultOption()
//	fmt.Println(opt.PreprocessLaTeX) // true
type ParseOption struct {
	SpeculativeRewrite bool
	PreprocessLaTeX    bool
}

// DefaultOption returns sensible defaults.
//
// Example:
//
//	opt := parser.DefaultOption()
//	fmt.Println(opt.SpeculativeRewrite) // false
func DefaultOption() ParseOption {
	return ParseOption{
		SpeculativeRewrite: false,
		PreprocessLaTeX:    true,
	}
}

// StreamOption returns options suitable for streaming/incremental rendering.
//
// Example:
//
//	opt := parser.StreamOption()
//	fmt.Println(opt.SpeculativeRewrite) // true
func StreamOption() ParseOption {
	return ParseOption{
		SpeculativeRewrite: true,
		PreprocessLaTeX:    true,
	}
}

// Parse parses markdown text into an AST.
//
// Example:
//
//	doc := parser.Parse("# Hello world", parser.DefaultOption())
//	fmt.Println(doc.Children[0].Type) // prints 1 (NodeHeading)
func Parse(src string, opt ParseOption) *Node {
	src = strings.TrimPrefix(src, "\ufeff")
	if opt.PreprocessLaTeX {
		src = preprocessLaTeX(src)
	}
	lines := splitLines(src)
	doc := parseDocument(lines)
	if opt.SpeculativeRewrite {
		rewriteSpeculative(doc)
	}
	ComputeIDs(doc)
	return doc
}

// splitLines splits on LF and normalizes CRLF/CR line endings first, so that
// Windows-style input does not leave stray carriage returns behind.
func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.Split(s, "\n")
}

// ── Block Parser ────────────────────────────────────────────────────────────

type blockParser struct {
	lines      []string
	pos        int
	quoteDepth int // enclosing blockquote depth (0 = top level)
}

func parseDocument(lines []string) *Node {
	bp := &blockParser{lines: lines, pos: 0}
	doc := NewNode(NodeDocument)
	bp.parseBlocks(doc)
	return doc
}

func (bp *blockParser) parseBlocks(parent *Node) {
	for bp.pos < len(bp.lines) {
		start := bp.pos
		bp.parseBlock(parent)
		if bp.pos == start {
			// Defensive: a block parser must always consume input. If it did
			// not, keep the line as literal text instead of spinning forever.
			if text := strings.TrimSpace(bp.lines[bp.pos]); text != "" {
				para := NewNode(NodeParagraph)
				tn := NewNode(NodeText)
				tn.Text = bp.lines[bp.pos]
				para.Append(tn)
				parent.Append(para)
			}
			bp.pos++
		}
	}
}

func (bp *blockParser) parseBlock(parent *Node) {
	if bp.pos >= len(bp.lines) {
		return
	}
	line := bp.lines[bp.pos]
	trimmed := strings.TrimLeft(line, " ")

	// Blank line (including lines that only contain tabs or other whitespace)
	if strings.TrimSpace(line) == "" {
		bp.pos++
		return
	}
	// Thematic break
	if isThematicBreak(trimmed) {
		parent.Append(NewNode(NodeThematicBreak))
		bp.pos++
		return
	}
	// ATX Heading
	if heading, consumed := bp.tryParseHeading(); heading != nil {
		bp.pos += consumed
		parent.Append(heading)
		return
	}
	// Fenced code block
	if isFenceStart(trimmed) {
		bp.parseFencedCodeBlock(parent, trimmed[0])
		return
	}
	// Blockquote
	if trimmed[0] == '>' {
		bp.parseBlockquote(parent, bp.quoteDepth)
		return
	}
	// Unordered list
	if isUnorderedListStart(trimmed) {
		bp.parseUnorderedList(parent)
		return
	}
	// Ordered list
	if isOrderedListStart(trimmed) {
		bp.parseOrderedList(parent)
		return
	}
	// Table: header row followed by a separator row
	if isTableStart(bp.lines, bp.pos) {
		bp.parseTable(parent)
		return
	}
	// Indented code block (4 spaces or 1 tab)
	if isIndentedCodeStart(line) {
		bp.parseIndentedCodeBlock(parent)
		return
	}
	// Paragraph
	bp.parseParagraph(parent)
}

// ── Heading ─────────────────────────────────────────────────────────────────

func (bp *blockParser) tryParseHeading() (*Node, int) {
	line := bp.lines[bp.pos]

	// Up to three leading spaces are allowed; four means indented code.
	indent := 0
	for indent < len(line) && line[indent] == ' ' {
		indent++
	}
	if indent > 3 {
		return nil, 0
	}

	i := indent
	for i < len(line) && line[i] == '#' {
		i++
	}
	level := i - indent
	if level == 0 || level > 6 {
		return nil, 0
	}
	if i < len(line) && line[i] != ' ' && line[i] != '\t' {
		return nil, 0
	}
	j := i
	for j < len(line) && (line[j] == ' ' || line[j] == '\t') {
		j++
	}
	text := strings.TrimRight(line[j:], " \t")
	// Remove a closing hash sequence only when it is preceded by whitespace,
	// so that "# C#" keeps its trailing hash.
	k := len(text)
	for k > 0 && text[k-1] == '#' {
		k--
	}
	if k < len(text) && (k == 0 || text[k-1] == ' ' || text[k-1] == '\t') {
		text = strings.TrimRight(text[:k], " \t")
	}

	node := NewNode(NodeHeading)
	node.Level = level
	parseInline(node, text)
	return node, 1
}

// ── Thematic Break ──────────────────────────────────────────────────────────

func isThematicBreak(line string) bool {
	trimmed := strings.TrimSpace(line)
	if len(trimmed) < 3 {
		return false
	}
	ch := trimmed[0]
	if ch != '-' && ch != '*' && ch != '_' {
		return false
	}
	count := 0
	for _, r := range trimmed {
		if r == rune(ch) {
			count++
		} else if r != ' ' && r != '\t' {
			return false
		}
	}
	return count >= 3
}

// ── Fenced Code Block ───────────────────────────────────────────────────────

func isFenceStart(line string) bool {
	trimmed := strings.TrimLeft(line, " ")
	if len(trimmed) < 3 {
		return false
	}
	ch := trimmed[0]
	if ch != '`' && ch != '~' {
		return false
	}
	count := 0
	for count < len(trimmed) && trimmed[count] == ch {
		count++
	}
	return count >= 3
}

func (bp *blockParser) parseFencedCodeBlock(parent *Node, fenceChar byte) {
	firstLine := bp.lines[bp.pos]
	trimmed := strings.TrimLeft(firstLine, " ")
	fenceLen := 0
	for fenceLen < len(trimmed) && trimmed[fenceLen] == fenceChar {
		fenceLen++
	}
	info := strings.TrimSpace(trimmed[fenceLen:])
	lang := ""
	if idx := strings.IndexAny(info, " \t"); idx >= 0 {
		lang = info[:idx]
	} else {
		lang = info
	}
	bp.pos++

	var codeLines []string
	for bp.pos < len(bp.lines) {
		line := bp.lines[bp.pos]
		trimmedLine := strings.TrimLeft(line, " ")
		if len(trimmedLine) >= fenceLen {
			allFence := true
			for k := 0; k < fenceLen; k++ {
				if trimmedLine[k] != fenceChar {
					allFence = false
					break
				}
			}
			if allFence && strings.TrimSpace(trimmedLine[fenceLen:]) == "" {
				bp.pos++
				goto done
			}
		}
		codeLines = append(codeLines, line)
		bp.pos++
	}
done:
	node := NewNode(NodeFencedCodeBlock)
	node.Language = lang
	node.Code = strings.Join(codeLines, "\n")
	parent.Append(node)
}

// ── Indented Code Block (mirrors CommonMark 4-space rule) ───────────────────

func isIndentedCodeStart(line string) bool {
	if len(line) == 0 {
		return false
	}
	// 4 spaces or 1 tab
	if len(line) >= 4 && line[:4] == "    " {
		return true
	}
	if line[0] == '\t' {
		return true
	}
	return false
}

func (bp *blockParser) parseIndentedCodeBlock(parent *Node) {
	var codeLines []string
	for bp.pos < len(bp.lines) {
		line := bp.lines[bp.pos]
		if strings.TrimSpace(line) == "" {
			// Blank line: check if next non-blank line is still indented
			peek := bp.pos + 1
			for peek < len(bp.lines) && strings.TrimSpace(bp.lines[peek]) == "" {
				peek++
			}
			if peek < len(bp.lines) && isIndentedCodeStart(bp.lines[peek]) {
				codeLines = append(codeLines, "")
				bp.pos++
				continue
			}
			break
		}
		if !isIndentedCodeStart(line) {
			break
		}
		// Strip leading 4 spaces or 1 tab
		if len(line) >= 4 && line[:4] == "    " {
			codeLines = append(codeLines, line[4:])
		} else if line[0] == '\t' {
			codeLines = append(codeLines, line[1:])
		} else {
			codeLines = append(codeLines, line)
		}
		bp.pos++
	}
	if len(codeLines) == 0 {
		return
	}
	node := NewNode(NodeIndentedCodeBlock)
	node.Code = strings.Join(codeLines, "\n")
	parent.Append(node)
}

// ── Blockquote (recursive nesting support) ──────────────────────────────────

func (bp *blockParser) parseBlockquote(parent *Node, depth int) {
	node := NewNode(NodeBlockquote)
	node.QuoteLevel = depth

	var innerLines []string
	for bp.pos < len(bp.lines) {
		line := bp.lines[bp.pos]
		trimmed := strings.TrimLeft(line, " ")
		if trimmed == "" {
			if bp.pos+1 < len(bp.lines) {
				nextTrim := strings.TrimLeft(bp.lines[bp.pos+1], " ")
				if len(nextTrim) > 0 && nextTrim[0] == '>' {
					bp.pos++
					innerLines = append(innerLines, "")
					continue
				}
			}
			break
		}
		if trimmed[0] != '>' {
			break
		}
		content := trimmed[1:]
		if len(content) > 0 && content[0] == ' ' {
			content = content[1:]
		}
		innerLines = append(innerLines, content)
		bp.pos++
	}

	// Recursively parse inner content; nested quotes get depth+1.
	subParser := &blockParser{lines: innerLines, pos: 0, quoteDepth: depth + 1}
	subParser.parseBlocks(node)
	parent.Append(node)
}

// ── Unordered List ──────────────────────────────────────────────────────────

func isUnorderedListStart(line string) bool {
	trimmed := strings.TrimLeft(line, " ")
	if len(trimmed) < 2 {
		return false
	}
	ch := trimmed[0]
	if ch != '-' && ch != '*' && ch != '+' {
		return false
	}
	return len(trimmed) > 1 && (trimmed[1] == ' ' || trimmed[1] == '\t')
}

func (bp *blockParser) parseUnorderedList(parent *Node) {
	node := NewNode(NodeUnorderedList)
	node.Ordered = false

	for bp.pos < len(bp.lines) {
		line := bp.lines[bp.pos]
		trimmed := strings.TrimLeft(line, " ")
		if trimmed == "" {
			if bp.pos+1 < len(bp.lines) && isUnorderedListStart(bp.lines[bp.pos+1]) {
				bp.pos++
				continue
			}
			break
		}
		if !isUnorderedListStart(trimmed) {
			if len(node.Children) > 0 {
				lastItem := node.Children[len(node.Children)-1]
				contText := strings.TrimLeft(line, " ")
				contNode := NewNode(NodeText)
				contNode.Text = "\n" + contText
				lastItem.Append(contNode)
				bp.pos++
				continue
			}
			break
		}
		markerLen := 1
		content := trimmed[markerLen:]
		if len(content) > 0 && content[0] == ' ' {
			content = content[1:]
		}
		listItem := NewNode(NodeListItem)

		// Task list checkbox — strip BEFORE parseInline so '[' isn't misinterpreted as link
		if strings.HasPrefix(content, "[ ] ") {
			listItem.Checked = false
			listItem.IsTaskItem = true
			content = content[4:]
		} else if strings.HasPrefix(content, "[x] ") || strings.HasPrefix(content, "[X] ") {
			listItem.Checked = true
			listItem.IsTaskItem = true
			content = content[4:]
		}

		para := NewNode(NodeParagraph)
		parseInline(para, content)
		listItem.Append(para)

		// Detect startsWithBold (mirrors Swift ListItem+.swift)
		if len(para.Children) > 0 && para.Children[0].Type == NodeStrong {
			listItem.StartsWithBold = true
		}

		node.Append(listItem)
		bp.pos++
	}
	parent.Append(node)
}

// ── Ordered List ────────────────────────────────────────────────────────────

func isOrderedListStart(line string) bool {
	trimmed := strings.TrimLeft(line, " ")
	i := 0
	for i < len(trimmed) && trimmed[i] >= '0' && trimmed[i] <= '9' {
		i++
	}
	if i == 0 || i > 9 || i >= len(trimmed) {
		return false
	}
	return (trimmed[i] == '.' || trimmed[i] == ')') && i+1 < len(trimmed) && trimmed[i+1] == ' '
}

func parseOrderedListStart(line string) (int, int, string) {
	trimmed := strings.TrimLeft(line, " ")
	i := 0
	for i < len(trimmed) && trimmed[i] >= '0' && trimmed[i] <= '9' {
		i++
	}
	num := 0
	for j := 0; j < i; j++ {
		num = num*10 + int(trimmed[j]-'0')
	}
	delimLen := 2
	content := trimmed[i+delimLen:]
	return num, i + delimLen, content
}

func (bp *blockParser) parseOrderedList(parent *Node) {
	node := NewNode(NodeOrderedList)
	node.Ordered = true
	first := true

	for bp.pos < len(bp.lines) {
		line := bp.lines[bp.pos]
		trimmed := strings.TrimLeft(line, " ")
		if trimmed == "" {
			if bp.pos+1 < len(bp.lines) && isOrderedListStart(bp.lines[bp.pos+1]) {
				bp.pos++
				continue
			}
			break
		}
		if !isOrderedListStart(trimmed) {
			if len(node.Children) > 0 {
				lastItem := node.Children[len(node.Children)-1]
				contText := strings.TrimLeft(line, " ")
				contNode := NewNode(NodeText)
				contNode.Text = "\n" + contText
				lastItem.Append(contNode)
				bp.pos++
				continue
			}
			break
		}
		num, _, content := parseOrderedListStart(trimmed)
		if first {
			node.StartNum = num
			first = false
		}
		listItem := NewNode(NodeListItem)

		// Task list — strip BEFORE parseInline
		if strings.HasPrefix(content, "[ ] ") {
			listItem.Checked = false
			listItem.IsTaskItem = true
			content = content[4:]
		} else if strings.HasPrefix(content, "[x] ") || strings.HasPrefix(content, "[X] ") {
			listItem.Checked = true
			listItem.IsTaskItem = true
			content = content[4:]
		}

		para := NewNode(NodeParagraph)
		parseInline(para, content)
		listItem.Append(para)

		// Detect startsWithBold
		if len(para.Children) > 0 && para.Children[0].Type == NodeStrong {
			listItem.StartsWithBold = true
		}

		node.Append(listItem)
		bp.pos++
	}
	parent.Append(node)
}

// ── Table ───────────────────────────────────────────────────────────────────

func isTableSeparator(line string) bool {
	trimmed := strings.TrimSpace(line)
	if len(trimmed) < 3 {
		return false
	}
	hasDash := false
	hasPipe := false
	for _, r := range trimmed {
		if r == '-' {
			hasDash = true
		} else if r == '|' {
			hasPipe = true
		} else if r != ' ' && r != ':' {
			return false
		}
	}
	return hasDash && hasPipe
}

// isTableStart reports whether a table begins at lines[pos]: a header row
// containing a pipe followed by a separator row with the same cell count.
// A leading pipe is optional, as in GFM.
func isTableStart(lines []string, pos int) bool {
	if pos+1 >= len(lines) {
		return false
	}
	header := strings.TrimSpace(lines[pos])
	if !strings.Contains(header, "|") {
		return false
	}
	if !isTableSeparator(lines[pos+1]) {
		return false
	}
	return len(parseTableRow(header)) == len(parseTableRow(lines[pos+1]))
}

// parseTableRow splits a table row on unescaped pipes that are outside code
// spans. Escapes are kept for the inline parser to resolve.
func parseTableRow(line string) []string {
	trimmed := strings.TrimSpace(line)
	if len(trimmed) > 0 && trimmed[0] == '|' {
		trimmed = trimmed[1:]
	}
	if len(trimmed) > 0 && trimmed[len(trimmed)-1] == '|' && !isEscapedAt(trimmed, len(trimmed)-1) {
		trimmed = trimmed[:len(trimmed)-1]
	}

	var cells []string
	var cur strings.Builder
	for i := 0; i < len(trimmed); {
		switch {
		case trimmed[i] == '\\' && i+1 < len(trimmed):
			cur.WriteByte(trimmed[i])
			cur.WriteByte(trimmed[i+1])
			i += 2
		case trimmed[i] == '`':
			run := 0
			for i+run < len(trimmed) && trimmed[i+run] == '`' {
				run++
			}
			cur.WriteString(trimmed[i : i+run])
			i += run
			if end := findCodeSpanEnd(trimmed, i, run); end >= 0 {
				cur.WriteString(trimmed[i:end])
				i = end
			}
		case trimmed[i] == '|':
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
			i++
		default:
			cur.WriteByte(trimmed[i])
			i++
		}
	}
	cells = append(cells, strings.TrimSpace(cur.String()))
	return cells
}

// isEscapedAt reports whether the byte at s[i] is preceded by an odd number of backslashes.
func isEscapedAt(s string, i int) bool {
	escaped := false
	for j := i - 1; j >= 0 && s[j] == '\\'; j-- {
		escaped = !escaped
	}
	return escaped
}

// tableAlignments maps separator cells (---, :--, --:, :--:) to alignments.
func tableAlignments(cells []string) []string {
	aligns := make([]string, len(cells))
	for i, c := range cells {
		left := strings.HasPrefix(c, ":")
		right := strings.HasSuffix(c, ":")
		switch {
		case left && right:
			aligns[i] = "center"
		case right:
			aligns[i] = "right"
		case left:
			aligns[i] = "left"
		}
	}
	return aligns
}

func (bp *blockParser) parseTable(parent *Node) {
	node := NewNode(NodeTable)

	headerCells := parseTableRow(bp.lines[bp.pos])
	bp.pos++

	if bp.pos < len(bp.lines) && isTableSeparator(bp.lines[bp.pos]) {
		node.Align = tableAlignments(parseTableRow(bp.lines[bp.pos]))
		bp.pos++
	}

	var rows [][]string
	for bp.pos < len(bp.lines) {
		line := bp.lines[bp.pos]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || !strings.Contains(trimmed, "|") {
			break
		}
		cells := parseTableRow(line)
		for len(cells) < len(headerCells) {
			cells = append(cells, "")
		}
		if len(cells) > len(headerCells) {
			cells = cells[:len(headerCells)]
		}
		rows = append(rows, cells)
		bp.pos++
	}

	// Header row
	headerNode := NewNode(NodeTableRow)
	headerNode.IsTableHeader = true
	for _, cell := range headerCells {
		cellNode := NewNode(NodeTableCell)
		cellNode.IsTableHeader = true
		parseInline(cellNode, cell)
		headerNode.Append(cellNode)
	}
	node.Append(headerNode)

	// Body rows
	for _, row := range rows {
		rowNode := NewNode(NodeTableRow)
		for _, cell := range row {
			cellNode := NewNode(NodeTableCell)
			parseInline(cellNode, cell)
			rowNode.Append(cellNode)
		}
		node.Append(rowNode)
	}
	parent.Append(node)
}

// ── Paragraph ───────────────────────────────────────────────────────────────

func (bp *blockParser) parseParagraph(parent *Node) {
	var lines []string
	for bp.pos < len(bp.lines) {
		line := bp.lines[bp.pos]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			break
		}
		if isThematicBreak(trimmed) {
			break
		}
		if isAtxHeading(trimmed) {
			break
		}
		if isFenceStart(trimmed) {
			break
		}
		if trimmed[0] == '>' {
			break
		}
		if isUnorderedListStart(trimmed) {
			break
		}
		if isOrderedListStart(trimmed) {
			break
		}
		if isIndentedCodeStart(line) {
			break
		}
		if isTableStart(bp.lines, bp.pos) {
			break
		}
		lines = append(lines, line)
		bp.pos++
	}
	if len(lines) == 0 {
		// Never return without consuming a line; parseBlocks relies on progress.
		lines = append(lines, bp.lines[bp.pos])
		bp.pos++
	}
	node := NewNode(NodeParagraph)
	text := strings.Join(lines, "\n")
	parseInline(node, text)
	parent.Append(node)
}

func isAtxHeading(line string) bool {
	i := 0
	for i < len(line) && line[i] == '#' {
		i++
	}
	return i >= 1 && i <= 6 && i < len(line) && (line[i] == ' ' || line[i] == '\t')
}

// ── Inline Parser ───────────────────────────────────────────────────────────

type inlineParser struct {
	text string
	pos  int
}

func parseInline(parent *Node, text string) {
	ip := &inlineParser{text: text, pos: 0}
	ip.parse(parent)
}

func (ip *inlineParser) parse(parent *Node) {
	for ip.pos < len(ip.text) {
		ch := ip.text[ip.pos]
		switch ch {
		case '`':
			ip.parseCodeSpan(parent)
		case '*':
			ip.parseEmphasis(parent, '*')
		case '_':
			ip.parseEmphasis(parent, '_')
		case '~':
			if ip.pos+1 < len(ip.text) && ip.text[ip.pos+1] == '~' {
				ip.parseStrikethrough(parent)
			} else {
				ip.emitText(parent, "~")
			}
		case '[':
			ip.parseLinkOrImage(parent)
		case '!':
			if ip.pos+1 < len(ip.text) && ip.text[ip.pos+1] == '[' {
				ip.parseImage(parent)
			} else {
				ip.emitText(parent, "!")
			}
		case '<':
			if !ip.tryParseAutolink(parent) {
				ip.emitText(parent, "<")
			}
		case '\\':
			if ip.pos+1 < len(ip.text) {
				next := ip.text[ip.pos+1]
				if next == '\n' {
					parent.Append(NewNode(NodeHardBreak))
				} else {
					// Append directly: emitText would advance separately and
					// swallow the following character.
					node := NewNode(NodeText)
					node.Text = string(next)
					parent.Append(node)
				}
				ip.pos += 2
			} else {
				ip.emitText(parent, "\\")
			}
		case '\n':
			if ip.pos >= 2 && ip.text[ip.pos-2] == ' ' && ip.text[ip.pos-1] == ' ' {
				removeTrailingSpaces(parent)
				parent.Append(NewNode(NodeHardBreak))
				ip.pos++
			} else {
				parent.Append(NewNode(NodeSoftBreak))
				ip.pos++
			}
		default:
			start := ip.pos
			for ip.pos < len(ip.text) {
				c := ip.text[ip.pos]
				if c == '`' || c == '*' || c == '_' || c == '~' || c == '[' || c == '!' || c == '<' || c == '\\' || c == '\n' {
					break
				}
				ip.pos++
			}
			if ip.pos > start {
				node := NewNode(NodeText)
				node.Text = ip.text[start:ip.pos]
				parent.Append(node)
			}
		}
	}
}

func (ip *inlineParser) emitText(parent *Node, text string) {
	node := NewNode(NodeText)
	node.Text = text
	parent.Append(node)
	ip.pos += len(text)
}

// ── Code Span ───────────────────────────────────────────────────────────────

func (ip *inlineParser) parseCodeSpan(parent *Node) {
	start := ip.pos
	backtickCount := 0
	for ip.pos < len(ip.text) && ip.text[ip.pos] == '`' {
		backtickCount++
		ip.pos++
	}
	for ip.pos < len(ip.text) {
		if ip.text[ip.pos] == '`' {
			endCount := 0
			endPos := ip.pos
			for endPos < len(ip.text) && ip.text[endPos] == '`' {
				endCount++
				endPos++
			}
			if endCount == backtickCount {
				code := ip.text[start+backtickCount : ip.pos]
				if len(code) > 0 && code[0] == ' ' && code[len(code)-1] == ' ' && len(code) > 2 {
					code = code[1 : len(code)-1]
				}
				node := NewNode(NodeCodeSpan)
				node.Text = code
				parent.Append(node)
				ip.pos = endPos
				return
			}
			ip.pos = endPos
		} else {
			ip.pos++
		}
	}
	ip.pos = start
	ip.emitText(parent, "`")
}

// ── Emphasis / Strong ───────────────────────────────────────────────────────

func (ip *inlineParser) parseEmphasis(parent *Node, delim byte) {
	start := ip.pos
	count := 0
	for ip.pos < len(ip.text) && ip.text[ip.pos] == delim {
		count++
		ip.pos++
	}
	if count > 3 {
		ip.pos = start + 1
		node := NewNode(NodeText)
		node.Text = string(delim)
		parent.Append(node)
		return
	}
	delimStr := strings.Repeat(string(delim), count)

	if !canOpenEmphasis(ip.text, start, ip.pos, delim) {
		ip.pos = start + count
		node := NewNode(NodeText)
		node.Text = delimStr
		parent.Append(node)
		return
	}

	closer, _ := findEmphasisCloser(ip.text, ip.pos, delim, count)
	if closer < 0 {
		ip.pos = start + count
		node := NewNode(NodeText)
		node.Text = delimStr
		// Remember that this was a valid opener so the streaming rewriter can
		// close it speculatively once more text arrives.
		node.OpenDelimiter = true
		parent.Append(node)
		return
	}

	innerText := ip.text[ip.pos:closer]
	if innerText == "" {
		ip.pos = start + count
		node := NewNode(NodeText)
		node.Text = delimStr
		parent.Append(node)
		return
	}

	switch count {
	case 2:
		node := NewNode(NodeStrong)
		parseInline(node, innerText)
		parent.Append(node)
	case 3:
		// ***x*** is emphasis wrapping strong.
		strong := NewNode(NodeStrong)
		parseInline(strong, innerText)
		em := NewNode(NodeEmphasis)
		em.Append(strong)
		parent.Append(em)
	default:
		node := NewNode(NodeEmphasis)
		parseInline(node, innerText)
		parent.Append(node)
	}
	// Consume only the delimiters we matched; an over-long closing run leaves
	// the remainder as literal text.
	ip.pos = closer + count
}

// canOpenEmphasis applies a simplified version of the CommonMark flanking
// rules: the delimiter must be followed by non-space, and `_` may not open
// emphasis inside a word (so snake_case stays literal).
func canOpenEmphasis(s string, start, after int, delim byte) bool {
	if after >= len(s) {
		return false
	}
	switch s[after] {
	case ' ', '\t', '\n':
		return false
	}
	if delim == '_' && start > 0 && isWordChar(s[start-1]) {
		return false
	}
	return true
}

// findEmphasisCloser returns the index of the closing delimiter run and its length.
func findEmphasisCloser(s string, from int, delim byte, count int) (int, int) {
	for i := from; i < len(s); {
		if s[i] != delim {
			i++
			continue
		}
		runStart := i
		run := 0
		for i < len(s) && s[i] == delim {
			run++
			i++
		}
		if runStart == 0 {
			continue
		}
		switch s[runStart-1] {
		case ' ', '\t', '\n':
			continue
		}
		if delim == '_' && i < len(s) && isWordChar(s[i]) {
			continue
		}
		if run >= count {
			return runStart, run
		}
	}
	return -1, 0
}

func isWordChar(b byte) bool {
	return b == '_' || b >= 0x80 ||
		(b >= '0' && b <= '9') ||
		(b >= 'a' && b <= 'z') ||
		(b >= 'A' && b <= 'Z')
}

// ── Strikethrough ───────────────────────────────────────────────────────────

func (ip *inlineParser) parseStrikethrough(parent *Node) {
	ip.pos += 2
	idx := strings.Index(ip.text[ip.pos:], "~~")
	if idx < 0 {
		node := NewNode(NodeText)
		node.Text = "~~"
		parent.Append(node)
		return
	}
	innerText := ip.text[ip.pos : ip.pos+idx]
	node := NewNode(NodeStrikethrough)
	parseInline(node, innerText)
	parent.Append(node)
	ip.pos += idx + 2
}

// ── Link / Image ────────────────────────────────────────────────────────────

func (ip *inlineParser) parseLinkOrImage(parent *Node) {
	innerStart := ip.pos + 1
	closeBracket := findClosingBracket(ip.text, ip.pos)
	if closeBracket < 0 {
		ip.emitText(parent, "[")
		return
	}
	if closeBracket+1 < len(ip.text) && ip.text[closeBracket+1] == '(' {
		urlStart := closeBracket + 2
		urlEnd := strings.IndexByte(ip.text[urlStart:], ')')
		if urlEnd < 0 {
			ip.emitText(parent, "[")
			return
		}
		urlEnd += urlStart
		url := ip.text[urlStart:urlEnd]
		title := ""
		if spaceIdx := strings.LastIndex(url, ` "`); spaceIdx >= 0 && strings.HasSuffix(url, `"`) {
			title = url[spaceIdx+2 : len(url)-1]
			url = url[:spaceIdx]
		}
		node := NewNode(NodeLink)
		node.URL = url
		node.Title = title
		parseInline(node, ip.text[innerStart:closeBracket])
		parent.Append(node)
		ip.pos = urlEnd + 1
		return
	}
	ip.emitText(parent, "[")
}

func (ip *inlineParser) parseImage(parent *Node) {
	innerStart := ip.pos + 2
	closeBracket := -1
	depth := 0
	for i := innerStart; i < len(ip.text); i++ {
		if ip.text[i] == '[' {
			depth++
		} else if ip.text[i] == ']' {
			if depth == 0 {
				closeBracket = i
				break
			}
			depth--
		}
	}
	if closeBracket < 0 {
		ip.emitText(parent, "!")
		return
	}
	if closeBracket+1 < len(ip.text) && ip.text[closeBracket+1] == '(' {
		urlStart := closeBracket + 2
		urlEnd := strings.IndexByte(ip.text[urlStart:], ')')
		if urlEnd < 0 {
			ip.emitText(parent, "!")
			return
		}
		urlEnd += urlStart
		url := ip.text[urlStart:urlEnd]
		title := ""
		if spaceIdx := strings.LastIndex(url, ` "`); spaceIdx >= 0 && strings.HasSuffix(url, `"`) {
			title = url[spaceIdx+2 : len(url)-1]
			url = url[:spaceIdx]
		}
		node := NewNode(NodeImage)
		node.URL = url
		node.Title = title
		altNode := NewNode(NodeText)
		altNode.Text = ip.text[innerStart:closeBracket]
		node.Append(altNode)
		parent.Append(node)
		ip.pos = urlEnd + 1
		return
	}
	ip.emitText(parent, "!")
}

func findClosingBracket(text string, openPos int) int {
	depth := 0
	for i := openPos; i < len(text); i++ {
		if text[i] == '[' {
			depth++
		} else if text[i] == ']' {
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// ── Autolink ────────────────────────────────────────────────────────────────

func (ip *inlineParser) tryParseAutolink(parent *Node) bool {
	if ip.text[ip.pos] != '<' {
		return false
	}
	end := strings.IndexByte(ip.text[ip.pos+1:], '>')
	if end < 0 {
		return false
	}
	end += ip.pos + 1
	inner := ip.text[ip.pos+1 : end]
	if isURL(inner) || isEmail(inner) {
		node := NewNode(NodeAutolink)
		node.URL = inner
		node.Text = inner
		parent.Append(node)
		ip.pos = end + 1
		return true
	}
	return false
}

func isURL(s string) bool {
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "ftp://")
}

func isEmail(s string) bool {
	at := strings.IndexByte(s, '@')
	return at > 0 && at < len(s)-1
}

// ── Helpers ─────────────────────────────────────────────────────────────────

func removeTrailingSpaces(parent *Node) {
	if len(parent.Children) == 0 {
		return
	}
	last := parent.Children[len(parent.Children)-1]
	if last.Type == NodeText {
		last.Text = strings.TrimRight(last.Text, " ")
		if last.Text == "" {
			parent.Children = parent.Children[:len(parent.Children)-1]
		}
	}
}
