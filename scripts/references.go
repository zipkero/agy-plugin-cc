package main

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// mention은 참고 문서를 적는 자리에 있는 백틱 값이나 링크 대상 하나다.
type mention struct {
	text   string
	isLink bool
}

type pathKind int

const (
	kindMissing pathKind = iota
	kindFile
	kindDir
	// kindTarget은 검토할 spec.md 자신이다.
	kindTarget
)

// citedReferences는 spec.md가 적은 참고 문서를 나눈 결과다.
type citedReferences struct {
	// hasReferenceLine은 입력 맥락에 `참고`가 든 줄이 있는지다.
	hasReferenceLine bool
	found            []string
	missing          []string
	// unchecked는 대조하지 않은 값을 문서에 적힌 그대로 담는다.
	unchecked []string
}

func (c citedReferences) noneFound() bool {
	return c.hasReferenceLine && len(c.found) == 0
}

var (
	// contextItem은 다른 항목의 설명에 나온 `입력 맥락`과 맞지 않도록 목록 항목의 맨 앞만 본다.
	contextItem   = regexp.MustCompile("^(?:[-*+]|[0-9]+[.)])\\s+[*_`]*입력 맥락(?:\\P{L}|$)")
	codeSpanRun   = regexp.MustCompile("`+")
	linkTarget    = regexp.MustCompile(`\]\(((?:[^()]|\([^()]*\))*)\)`)
	linkTitle     = regexp.MustCompile(`\s+(?:"[^"]*"|'[^']*')$`)
	lineNumber    = regexp.MustCompile(`:[0-9]+$`)
	urlScheme     = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]+://`)
	fileExtension = regexp.MustCompile(`\.[a-z][a-z0-9]*$`)
)

const specialChars = "<>*?|\"'(){}[]$=,;:"

// referencesCitedIn은 spec.md의 내용에서 참고 문서를 찾는다. specDir은 spec.md가 있는 폴더다.
func referencesCitedIn(spec, projectRoot, specDir string, kindOf func(path string) pathKind) citedReferences {
	mentions, hasReferenceLine := referenceMentions(spec)
	cited := citedReferences{hasReferenceLine: hasReferenceLine}
	for _, m := range mentions {
		value := m.path()
		if value == "" {
			// 링크가 #절만 가리키면 spec.md 자신이다.
			continue
		}
		base := projectRoot
		if m.isLink {
			base = specDir
		}
		path := filepath.Join(base, value)
		// Windows의 IsAbs는 드라이브 문자 없이 /로 시작하는 경로를 절대 경로로 보지 않는다.
		if filepath.IsAbs(value) || strings.HasPrefix(value, "/") {
			path = filepath.Clean(value)
		}

		rel, inside := relativeInside(projectRoot, path)
		if !inside || strings.HasPrefix(value, "~") || urlScheme.MatchString(value) {
			cited.unchecked = appendNew(cited.unchecked, m.text)
			continue
		}
		kind := kindOf(path)
		switch {
		case kind == kindTarget:
		case kind == kindFile:
			cited.found = appendNew(cited.found, path)
		case kind == kindDir, strings.HasSuffix(value, "/"), hasSpecialChar(rel):
			cited.unchecked = appendNew(cited.unchecked, m.text)
		case m.isLink, strings.Contains(value, "/"), fileExtension.MatchString(value):
			cited.missing = appendNew(cited.missing, path)
		default:
			cited.unchecked = appendNew(cited.unchecked, m.text)
		}
	}
	return cited
}

// path는 적힌 값에서 경로가 아닌 부분을 떼고 구분자를 /로 맞춘다.
func (m mention) path() string {
	value := m.text
	if m.isLink {
		value, _, _ = strings.Cut(value, "#")
	}
	value = lineNumber.ReplaceAllString(value, "")
	if m.isLink {
		// 링크 대상은 URL 표기라 공백이나 한글이 %로 적히는 경우가 있다.
		if decoded, err := url.PathUnescape(value); err == nil {
			value = decoded
		}
	}
	return strings.ReplaceAll(value, `\`, "/")
}

func relativeInside(root, path string) (rel string, inside bool) {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return "", false
	}
	rel = filepath.ToSlash(rel)
	return rel, rel != ".." && !strings.HasPrefix(rel, "../")
}

func hasSpecialChar(rel string) bool {
	return strings.ContainsAny(rel, specialChars) || strings.ContainsFunc(rel, unicode.IsSpace)
}

func appendNew(values []string, value string) []string {
	if slices.Contains(values, value) {
		return values
	}
	return append(values, value)
}

// referenceMentions는 `## 1.` 절의 입력 맥락에서 `참고`가 든 줄과 그 하위 줄의 값을 적힌 순서로 고른다.
func referenceMentions(spec string) (mentions []mention, hasReferenceLine bool) {
	const none = -1
	inSection, fence := false, ""
	contextIndent, referenceIndent := none, none
	for line := range strings.Lines(spec) {
		body := strings.TrimSpace(line)
		// 코드 블록 안의 #이나 들여쓰기는 문서의 구조가 아니다.
		if marker := fenceMarker(body); fence != "" || marker != "" {
			switch {
			case fence == "":
				fence = marker
			case strings.HasPrefix(marker, fence) && body == marker:
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(line, "# ") || strings.HasPrefix(line, "## ") {
			inSection = strings.HasPrefix(line, "## 1.")
			contextIndent, referenceIndent = none, none
			continue
		}
		if !inSection || body == "" {
			continue
		}

		indent := indentWidth(line)
		if indent <= contextIndent {
			contextIndent = none
		}
		if indent <= referenceIndent || contextIndent == none {
			referenceIndent = none
		}
		if contextIndent == none && contextItem.MatchString(body) {
			contextIndent = indent
		}
		if contextIndent == none {
			continue
		}
		if referenceIndent == none && strings.Contains(body, "참고") {
			referenceIndent = indent
			hasReferenceLine = true
		}
		if referenceIndent != none {
			mentions = append(mentions, mentionsIn(body)...)
		}
	}
	return mentions, hasReferenceLine
}

// fenceMarker는 코드 블록을 여닫는 줄이면 그 기호를, 아니면 빈 문자열을 돌려준다.
func fenceMarker(body string) string {
	for _, char := range []string{"`", "~"} {
		rest := strings.TrimLeft(body, char)
		if n := len(body) - len(rest); n >= 3 && !(char == "`" && strings.Contains(rest, "`")) {
			return body[:n]
		}
	}
	return ""
}

func indentWidth(line string) int {
	width := 0
	for _, r := range line {
		switch r {
		case ' ':
			width++
		case '\t':
			width += 4 - width%4
		default:
			return width
		}
	}
	return width
}

func mentionsIn(line string) []mention {
	type located struct {
		mention
		at int
	}
	var all []located
	add := func(text string, isLink bool, at int) {
		if text = strings.TrimSpace(text); text != "" {
			all = append(all, located{mention{text, isLink}, at})
		}
	}

	// 백틱 안의 괄호를 링크로 읽지 않도록, 백틱 값을 고른 자리를 지운 줄에서 링크를 찾는다.
	masked := []byte(line)
	runs := codeSpanRun.FindAllStringIndex(line, -1)
	for i := 0; i < len(runs); i++ {
		open := runs[i]
		for j := i + 1; j < len(runs); j++ {
			if end := runs[j]; end[1]-end[0] == open[1]-open[0] {
				add(line[open[1]:end[0]], false, open[0])
				for k := open[0]; k < end[1]; k++ {
					masked[k] = 0
				}
				i = j
				break
			}
		}
	}
	var linkTexts [][2]int
	for _, loc := range linkTarget.FindAllSubmatchIndex(masked, -1) {
		target := string(masked[loc[2]:loc[3]])
		if strings.ContainsRune(target, 0) {
			continue
		}
		target = linkTitle.ReplaceAllString(strings.TrimSpace(target), "")
		if strings.HasPrefix(target, "<") && strings.HasSuffix(target, ">") {
			target = target[1 : len(target)-1]
		}
		add(target, true, loc[2])
		if open := linkTextStart(masked, loc[0]); open >= 0 {
			linkTexts = append(linkTexts, [2]int{open, loc[0]})
		}
	}
	// 링크 글자 안의 백틱 값은 화면에 보이는 이름일 뿐 경로가 아니다.
	all = slices.DeleteFunc(all, func(l located) bool {
		return !l.isLink && slices.ContainsFunc(linkTexts, func(text [2]int) bool {
			return text[0] < l.at && l.at < text[1]
		})
	})
	slices.SortStableFunc(all, func(a, b located) int { return a.at - b.at })

	var mentions []mention
	for _, l := range all {
		mentions = append(mentions, l.mention)
	}
	return mentions
}

// linkTextStart는 closing 자리의 ]와 짝이 되는 [의 자리를 돌려준다. 짝이 없으면 -1이다.
func linkTextStart(line []byte, closing int) int {
	depth := 1
	for i := closing - 1; i >= 0; i-- {
		if i > 0 && line[i-1] == '\\' {
			continue
		}
		switch line[i] {
		case ']':
			depth++
		case '[':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// kindOnDisk는 디스크에 있는 것으로 경로를 구분한다. 볼 수 없는 경로는 없는 것으로 본다.
func kindOnDisk(target string) func(path string) pathKind {
	return func(path string) pathKind {
		info, err := os.Stat(path)
		if err != nil {
			return kindMissing
		}
		if info.IsDir() {
			return kindDir
		}
		if self, err := os.Stat(target); err == nil && os.SameFile(info, self) {
			return kindTarget
		}
		return kindFile
	}
}
