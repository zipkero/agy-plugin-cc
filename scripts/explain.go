package main

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	explainerName   = "agy-plugin-cc-explainer"
	explainerPrompt = "agent 정의에 적힌 대상을 설명하고 결과를 finish로 제출하라."

	explainerFrontmatter = `---
name: ` + explainerName + `
description: Read-only explainer
mainAgent: true
subagent: false
inheritCustomizations: false
excludeDefaultComponents: true
skills: []
tools: [run_command, finish]
---
`
)

type explainRequest struct {
	projectRoot string
	// model이 비어 있으면 agy의 기본 모델을 쓴다.
	model  string
	target string
}

func parseExplainRequest(args []string, stdin io.Reader) (explainRequest, error) {
	if len(args) != 2 || args[1] != "--input" {
		return explainRequest{}, fmt.Errorf("explain의 인자는 프로젝트 루트와 --input이어야 한다")
	}
	if !filepath.IsAbs(args[0]) {
		return explainRequest{}, fmt.Errorf("프로젝트 루트는 절대 경로여야 한다: %q", args[0])
	}
	input, err := io.ReadAll(stdin)
	if err != nil {
		return explainRequest{}, fmt.Errorf("stdin을 읽지 못했다: %w", err)
	}
	first, target, _ := strings.Cut(string(input), "\n")
	model, ok := strings.CutPrefix(first, "MODEL:")
	if !ok {
		return explainRequest{}, fmt.Errorf("stdin의 첫 줄이 MODEL:로 시작하지 않는다")
	}
	if isBlank(target) {
		return explainRequest{}, fmt.Errorf("stdin의 둘째 줄부터 설명할 대상이 없다")
	}
	return explainRequest{projectRoot: filepath.Clean(args[0]), model: strings.TrimSpace(model), target: target}, nil
}

type explanation struct {
	// failure가 비어 있지 않으면 text 대신 설명을 받지 못한 이유다.
	failure string
	model   string
	changes []change
	notice  string
	text    string
}

func (e explanation) render() string {
	var b strings.Builder
	if e.failure == "" {
		b.WriteString("EXPLAIN: OK\n\n")
	} else {
		b.WriteString("EXPLAIN: FAILED\n\n" + listSection("이유", []string{e.failure}))
	}
	if e.model != "" {
		b.WriteString("모델: " + indented(e.model, "  ") + "\n")
	}
	if len(e.changes) > 0 {
		b.WriteString(changeSection(e.changes))
	}
	if e.notice != "" {
		b.WriteString(listSection("알림", []string{e.notice}))
	}
	if e.failure == "" {
		b.WriteString("설명:\n" + normalized(e.text))
	}
	return b.String()
}

func explain(ctx context.Context, req explainRequest, stderr io.Writer) explanation {
	// 없는 폴더의 스냅샷은 오류 없이 비어 있다.
	if info, err := os.Stat(req.projectRoot); err != nil || !info.IsDir() {
		return explanation{failure: fmt.Sprintf("설명할 프로젝트 폴더가 없다: `%s`", req.projectRoot)}
	}
	var proj project
	var gitPaths []string
	before, err := withinSnapshotLimit(ctx, func(ctx context.Context) (snapshot, error) {
		proj = openProject(ctx, req.projectRoot)
		var err error
		if gitPaths, err = proj.gitPaths(ctx); err != nil {
			return nil, err
		}
		return proj.snapshot(ctx)
	})
	if err != nil {
		return explanation{failure: fmt.Sprintf("설명 전 프로젝트 파일의 상태를 확인하지 못했다: %v", err)}
	}

	runDir, err := os.MkdirTemp("", "agy-plugin-cc-")
	if err != nil {
		return explanation{failure: fmt.Sprintf("임시 실행 폴더를 만들지 못했다: %v", err)}
	}
	defer func() {
		if err := os.RemoveAll(runDir); err != nil {
			fmt.Fprintf(stderr, "임시 실행 폴더를 지우지 못했다: %s: %v\n", runDir, err)
		}
	}()

	fmt.Fprintln(stderr, "agy로 설명을 시작한다")
	res := askForExplanation(ctx, req, runDir, proj.root, gitPaths)
	after, err := withinSnapshotLimit(ctx, proj.snapshot)
	if err != nil {
		res.notice = fmt.Sprintf("설명 뒤 프로젝트 파일의 상태를 확인하지 못해 바뀐 파일이 있는지 알 수 없다: %v", err)
	} else {
		res.changes = changesBetween(before, after)
	}
	return res
}

// askForExplanation은 모델과 권한을 확인하고 agy에게 설명을 시킨다. 세 번의 agy 실행이 agyLimit 하나를 함께 쓴다.
func askForExplanation(ctx context.Context, req explainRequest, runDir, root string, gitPaths []string) explanation {
	ctx, cancel := context.WithTimeout(ctx, agyLimit)
	defer cancel()

	definition, err := explainerDefinition(root, req.target)
	if err != nil {
		return explanation{failure: fmt.Sprintf("agent 정의를 만들지 못했다: %v", err)}
	}
	schemaPath, err := writeAgent(runDir, explainerName, definition, "explain.json")
	if err != nil {
		return explanation{failure: fmt.Sprintf("임시 실행 폴더에 파일을 쓰지 못했다: %v", err)}
	}

	modelArgs := []string{"-p", "/model", "--output-format", "json"}
	if req.model != "" {
		modelArgs = append(modelArgs, "--model", req.model)
	}
	var model struct {
		ID    string `json:"id"`
		Label string `json:"label"`
	}
	if failure := askAgyCommand(ctx, runDir, &model, modelArgs...); failure != "" {
		return explanation{failure: "모델을 정하지 못했다: " + failure}
	}
	if isBlank(model.ID) {
		return explanation{failure: "모델을 정하지 못했다: agy의 응답에 모델 id가 없다"}
	}
	modelName := fmt.Sprintf("%s (%s)", cmp.Or(model.Label, model.ID), model.ID)

	settings, err := sandboxSettings(append([]string{root}, gitPaths...))
	if err != nil {
		return explanation{failure: fmt.Sprintf("agy 설정을 만들지 못했다: %v", err), model: modelName}
	}
	var permissions struct {
		Permissions []struct {
			Allow []string `json:"allow"`
		} `json:"permissions"`
	}
	if failure := askAgyCommand(ctx, runDir, &permissions,
		"-p", "/permissions", "--output-format", "json", "--sandbox", "--settings", settings); failure != "" {
		return explanation{failure: "agy의 권한 규칙을 확인하지 못했다: " + failure, model: modelName}
	}
	if len(permissions.Permissions) == 0 {
		return explanation{failure: "agy의 권한 규칙을 확인하지 못했다: agy의 응답에 permissions가 없다", model: modelName}
	}
	var escapes []string
	for _, scope := range permissions.Permissions {
		for _, rule := range scope.Allow {
			if strings.HasPrefix(rule, "command(") || strings.HasPrefix(rule, "write_file(") {
				escapes = append(escapes, "`"+rule+"`")
			}
		}
	}
	if len(escapes) > 0 {
		return explanation{
			failure: "agy에 샌드박스를 벗어나게 할 수 있는 허용 규칙이 있어 실행하지 않았다: " + strings.Join(escapes, ", "),
			model:   modelName,
		}
	}

	run := execAgy(ctx, runDir,
		"--agent", explainerName,
		"--sandbox",
		"--settings", settings,
		"--model", model.ID,
		"--output-format", "json",
		"--json-schema", schemaPath,
		"--print-timeout", "11m",
		"-p", explainerPrompt,
	)
	text, failure := explanationIn(run)
	return explanation{failure: failure, model: modelName, text: text}
}

func explainerDefinition(root, target string) (string, error) {
	instructions, err := prompts.ReadFile("prompts/explain.md")
	if err != nil {
		return "", err
	}
	return strings.Join([]string{
		explainerFrontmatter, string(instructions), "프로젝트 루트: " + root + "\n", "## 대상\n" + target,
	}, "\n"), nil
}

// sandboxSettings는 readable만 읽고 샌드박스 밖 실행은 거부하는 --settings 값을 만든다.
// agentMode를 비우지 않으면 agy가 기본으로 auto를 써서, 샌드박스 밖 실행을 스스로 승인한다.
func sandboxSettings(readable []string) (string, error) {
	var allow []string
	for _, path := range readable {
		if rule := "read_file(" + path + ")"; !slices.Contains(allow, rule) {
			allow = append(allow, rule)
		}
	}
	data, err := json.Marshal(map[string]any{
		"agentMode":               "",
		"toolPermission":          "proceed-in-sandbox",
		"allowNonWorkspaceAccess": false,
		"permissions":             map[string]any{"allow": allow},
	})
	return string(data), err
}

type agyResponse struct {
	Status           string `json:"status"`
	StructuredOutput struct {
		Explanation json.RawMessage `json:"explanation"`
	} `json:"structured_output"`
	Command struct {
		Data json.RawMessage `json:"data"`
	} `json:"command"`
}

func successfulResponse(run agyRun) (resp agyResponse, failure string) {
	if run.failure != "" {
		return resp, withStderr(run.failure, "agy", run.stderr)
	}
	if err := json.Unmarshal([]byte(run.stdout), &resp); err != nil {
		return resp, withStderr(fmt.Sprintf("agy의 응답을 읽지 못했다: %v", err), "agy", run.stderr)
	}
	if resp.Status != "SUCCESS" {
		return resp, withStderr(fmt.Sprintf("agy의 status가 SUCCESS가 아니다: %q", resp.Status), "agy", run.stderr)
	}
	return resp, ""
}

// askAgyCommand는 모델을 부르지 않는 agy 명령의 data를 dest에 읽는다.
func askAgyCommand(ctx context.Context, runDir string, dest any, args ...string) (failure string) {
	run := execAgy(ctx, runDir, args...)
	resp, failure := successfulResponse(run)
	if failure != "" {
		return failure
	}
	if err := json.Unmarshal(resp.Command.Data, dest); err != nil {
		return withStderr(fmt.Sprintf("agy의 command.data를 읽지 못했다: %v", err), "agy", run.stderr)
	}
	return ""
}

func explanationIn(run agyRun) (text, failure string) {
	resp, failure := successfulResponse(run)
	if failure != "" {
		return "", failure
	}
	if raw := resp.StructuredOutput.Explanation; len(raw) > 0 {
		if err := json.Unmarshal(raw, &text); err != nil {
			return "", withStderr(fmt.Sprintf("agy가 낸 설명이 문자열이 아니다: %v", err), "agy", run.stderr)
		}
	}
	// agy는 권한이 거부되면 답을 비운 채 SUCCESS와 exit 0으로 끝난다.
	if isBlank(text) {
		return "", withStderr("agy가 설명 없이 끝났다", "agy", run.stderr)
	}
	return text, ""
}
