package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	verdictPass    = "PASS"
	verdictFail    = "FAIL"
	verdictBlocked = "BLOCKED"
	verdictClarify = "NEEDS_CLARIFICATION"
)

// stderrTailBytes는 BLOCKED 이유에 붙일 agy stderr의 최대 길이다. 오류 메시지는 끝에 나온다.
const stderrTailBytes = 2000

type finding struct {
	Location    string `json:"location"`
	Problem     string `json:"problem"`
	Evidence    string `json:"evidence"`
	Consequence string `json:"consequence"`
	Suggestion  string `json:"suggestion"`
}

type findingField struct{ label, value string }

func (f finding) fields() []findingField {
	return []findingField{
		{"위치", f.Location},
		{"문제", f.Problem},
		{"근거", f.Evidence},
		{"결과", f.Consequence},
		{"제안", f.Suggestion},
	}
}

type response struct {
	Verdict   string
	Findings  []finding
	Questions []string
	Reason    string
	// read는 형식에 맞게 읽은 키다.
	read map[string]bool
}

func blocked(reasons ...string) result {
	return result{verdict: verdictBlocked, reasons: reasons}
}

// blockedBy는 agy의 판정 대신 reason으로 막힌 결과를 돌려준다. 이미 BLOCKED였으면 그 이유도 남긴다.
func (r result) blockedBy(reason string) result {
	reasons := []string{reason}
	if r.verdict == verdictBlocked {
		reasons = append(reasons, r.reasons...)
	}
	return blocked(reasons...)
}

// judge는 agy 실행 결과를 판정으로 바꾼다. 검토가 끝났다고 볼 수 없으면 언제나 BLOCKED다.
func judge(run agyRun) result {
	if run.failure != "" {
		return blocked(withStderr(run.failure, "agy", run.stderr))
	}
	resp, problems, err := parseResponse(run.stdout)
	if err != nil {
		return blocked(withStderr(err.Error(), "agy", run.stderr))
	}

	if resp.read["verdict"] && !isVerdict(resp.Verdict) {
		problems = append(problems, fmt.Sprintf("agy의 판정이 정해진 값이 아니다: %q", resp.Verdict))
	}
	if len(problems) > 0 {
		problems[len(problems)-1] = withStderr(problems[len(problems)-1], "agy", run.stderr)
	}
	problems = append(problems, inconsistencies(resp)...)
	if resp.Verdict == verdictBlocked && resp.read["reason"] {
		reason := resp.Reason
		if isBlank(reason) {
			reason = "agy가 이유를 적지 않았다"
		}
		return blocked(append([]string{reason}, problems...)...)
	}
	if len(problems) > 0 {
		return blocked(problems...)
	}
	return result{verdict: resp.Verdict, findings: resp.Findings, questions: nonBlank(resp.Questions)}
}

// parseResponse는 읽을 수 있는 키만 채운 응답과, 빠지거나 형식이 다른 키를 알리는 problems를 돌려준다.
func parseResponse(stdout string) (resp response, problems []string, err error) {
	var envelope struct {
		StructuredOutput json.RawMessage `json:"structured_output"`
	}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		return response{}, nil, fmt.Errorf("agy의 응답이 JSON이 아니다: %v", err)
	}
	if len(envelope.StructuredOutput) == 0 || string(envelope.StructuredOutput) == "null" {
		return response{}, nil, fmt.Errorf("agy의 응답에 structured_output이 없다")
	}
	// struct로 바로 읽으면 빠진 키와 빈 값이 구분되지 않는다.
	var values map[string]json.RawMessage
	if err := json.Unmarshal(envelope.StructuredOutput, &values); err != nil {
		return response{}, nil, fmt.Errorf("agy의 structured_output 형식이 다르다: %v", err)
	}
	resp.read = map[string]bool{}
	var missing []string
	for _, field := range []struct {
		key  string
		dest any
	}{
		{"verdict", &resp.Verdict},
		{"findings", &resp.Findings},
		{"questions", &resp.Questions},
		{"reason", &resp.Reason},
	} {
		value, ok := values[field.key]
		if !ok || string(value) == "null" {
			missing = append(missing, field.key)
		} else if err := json.Unmarshal(value, field.dest); err != nil {
			problems = append(problems, fmt.Sprintf("agy의 structured_output 형식이 다르다: %s: %v", field.key, err))
		} else {
			resp.read[field.key] = true
		}
	}
	if !resp.read["findings"] {
		// 형식이 다른 값은 읽다가 만 지적을 남긴다.
		resp.Findings = nil
	}
	if len(missing) > 0 {
		problems = append([]string{"agy의 응답에 필수 키가 없거나 값이 null이다: " + strings.Join(missing, ", ")}, problems...)
	}
	return resp, problems, nil
}

func isVerdict(v string) bool {
	switch v {
	case verdictPass, verdictFail, verdictBlocked, verdictClarify:
		return true
	}
	return false
}

// inconsistencies는 읽은 키끼리 맞지 않는 것을 찾는다. 읽지 못한 키는 이미 따로 알렸으므로 보지 않는다.
func inconsistencies(resp response) []string {
	var problems []string
	if resp.Verdict == verdictPass && len(resp.Findings) > 0 {
		problems = append(problems, "agy가 PASS라고 답했는데 지적이 있다")
	}
	if resp.Verdict == verdictFail && resp.read["findings"] && len(resp.Findings) == 0 {
		problems = append(problems, "agy가 FAIL이라고 답했는데 지적이 없다")
	}
	for i, f := range resp.Findings {
		var empty []string
		for _, field := range f.fields() {
			if isBlank(field.value) {
				empty = append(empty, field.label)
			}
		}
		if len(empty) > 0 {
			problems = append(problems, fmt.Sprintf("agy의 %d번째 지적에 빈 항목이 있다: %s", i+1, strings.Join(empty, ", ")))
		}
	}
	if resp.Verdict == verdictClarify && resp.read["questions"] && len(nonBlank(resp.Questions)) == 0 {
		problems = append(problems, "agy가 NEEDS_CLARIFICATION이라고 답했는데 질문이 없다")
	}
	return problems
}

func isBlank(s string) bool {
	return strings.TrimSpace(s) == ""
}

func nonBlank(values []string) []string {
	var kept []string
	for _, v := range values {
		if !isBlank(v) {
			kept = append(kept, v)
		}
	}
	return kept
}

func withStderr(reason, program, stderr string) string {
	tail := strings.TrimSpace(stderr)
	if tail == "" {
		return reason
	}
	if len(tail) > stderrTailBytes {
		start := len(tail) - stderrTailBytes
		for start < len(tail) && !utf8.RuneStart(tail[start]) {
			start++
		}
		tail = "…" + tail[start:]
	}
	return reason + "\n" + program + " stderr:\n" + tail
}
