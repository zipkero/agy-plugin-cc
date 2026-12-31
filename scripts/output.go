package main

import (
	"fmt"
	"path/filepath"
	"strings"
)

type result struct {
	verdict     string
	projectRoot string
	// target이 비어 있으면 문서 대신 --input으로 받은 글을 검토했다.
	target     string
	references []string
	findings   []finding
	questions  []string
	reasons    []string
	missing    []string
	changes    []change
	// unchecked는 spec.md의 참고 줄에 적혔지만 참고 문서로 보지 않아 대조하지 않은 값이다.
	unchecked []string
	// noReferenceFound는 spec.md에 참고 줄이 있는데 참고 문서를 하나도 찾지 못했는지다.
	noReferenceFound bool
}

func (r result) render() string {
	var sections []string
	switch r.verdict {
	case verdictPass:
		sections = append(r.documentSections(), r.extraQuestionSections()...)
	case verdictFail:
		sections = append(r.documentSections(), findingSection(r.findings))
		sections = append(sections, r.extraQuestionSections()...)
	case verdictBlocked:
		sections = append(sections, listSection("이유", r.reasons))
		if len(r.missing) > 0 {
			sections = append(sections, pathSection("없는 문서", r.missing))
		}
		if len(r.changes) > 0 {
			sections = append(sections, changeSection(r.changes))
		}
		sections = append(sections, r.noticeSections()...)
	case verdictClarify:
		sections = append(sections, questionSection(r.questions))
	}
	return "VERDICT: " + r.verdict + "\n\n" + strings.Join(sections, "\n")
}

func (r result) documentSections() []string {
	if r.target == "" {
		return []string{pathSection("대조한 프로젝트", []string{r.projectRoot})}
	}
	sections := []string{
		pathSection("검토한 문서", []string{r.target}),
		pathSection("대조한 문서", r.references),
	}
	if len(r.unchecked) > 0 {
		sections = append(sections, listSection("대조하지 않은 값", r.unchecked))
	}
	return append(sections, r.noticeSections()...)
}

// extraQuestionSections는 agy가 PASS나 FAIL과 함께 낸 질문을 돌려준다.
func (r result) extraQuestionSections() []string {
	if len(r.questions) == 0 {
		return nil
	}
	return []string{questionSection(r.questions)}
}

func (r result) noticeSections() []string {
	if !r.noReferenceFound {
		return nil
	}
	return []string{listSection("알림", []string{"`spec.md`의 입력 맥락에 `참고`가 든 줄이 있지만 참고 문서를 하나도 찾지 못했다"})}
}

func pathSection(title string, paths []string) string {
	if len(paths) == 0 {
		return listSection(title, []string{"없음"})
	}
	var items []string
	for _, path := range paths {
		items = append(items, filepath.ToSlash(path))
	}
	return listSection(title, items)
}

func listSection(title string, items []string) string {
	var b strings.Builder
	b.WriteString(title + ":\n")
	for _, item := range items {
		b.WriteString("- " + indented(item, "  ") + "\n")
	}
	return b.String()
}

func changeSection(changes []change) string {
	var items []string
	for _, c := range changes {
		items = append(items, c.kind+": "+quotedPath(c.path))
	}
	return listSection("바뀐 파일", items)
}

func findingSection(findings []finding) string {
	var b strings.Builder
	b.WriteString("지적:\n")
	for i, f := range findings {
		prefix := fmt.Sprintf("%d. ", i+1)
		indent := strings.Repeat(" ", len(prefix))
		for _, field := range f.fields() {
			b.WriteString(prefix + field.label + ": " + indented(field.value, indent+"  ") + "\n")
			prefix = indent
		}
	}
	return b.String()
}

func questionSection(questions []string) string {
	var b strings.Builder
	b.WriteString("질문:\n")
	for i, q := range questions {
		prefix := fmt.Sprintf("%d. ", i+1)
		b.WriteString(prefix + indented(q, strings.Repeat(" ", len(prefix))) + "\n")
	}
	return b.String()
}

// indented는 agy가 낸 글을 유효한 UTF-8과 LF로 맞추고 둘째 줄부터 들여 쓴다.
// 글 안의 줄이 VERDICT:로 시작해도 판정 줄로 읽히지 않게 한다.
func indented(text, indent string) string {
	return strings.ReplaceAll(strings.TrimSpace(normalized(text)), "\n", "\n"+indent)
}

// normalized는 text를 유효한 UTF-8과 LF로 맞춘다.
func normalized(text string) string {
	text = strings.ToValidUTF8(text, "\uFFFD")
	return strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)
}
