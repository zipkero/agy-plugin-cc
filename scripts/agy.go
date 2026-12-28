package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

//go:embed prompts
var prompts embed.FS

const (
	agentName = "agy-plugin-cc-reviewer"
	agyPrompt = "agent 정의에 적힌 문서를 검토하고 결과를 finish로 제출하라."

	// inheritCustomizations, excludeDefaultComponents, skills 중 하나라도 빠지면
	// ~/.gemini의 전역 규칙이나 전역 skill이 컨텍스트에 들어온다.
	// tools에 finish가 없으면 agy가 structured_output을 비운 채 성공으로 끝난다.
	agentFrontmatter = `---
name: ` + agentName + `
description: Read-only document reviewer
mainAgent: true
subagent: false
inheritCustomizations: false
excludeDefaultComponents: true
skills: []
tools: [read_file, finish]
---
`
)

// writeRunFiles는 agent 정의, JSON Schema, 프로젝트의 파일 목록을 실행 폴더에 쓰고 schema의 경로를 돌려준다.
func writeRunFiles(runDir string, st stage, docs documents, input string, files []string) (schemaPath string, err error) {
	var list strings.Builder
	for _, name := range files {
		list.WriteString(quotedPath(name) + "\n")
	}
	fileList := filepath.Join(runDir, "files.txt")
	if err := os.WriteFile(fileList, []byte(list.String()), 0o600); err != nil {
		return "", err
	}

	definition, err := agentDefinition(st, docs, input, fileList)
	if err != nil {
		return "", err
	}
	agentDir := filepath.Join(runDir, ".agents", "agents")
	if err := os.MkdirAll(agentDir, 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(agentDir, agentName+".md"), []byte(definition), 0o600); err != nil {
		return "", err
	}

	schema, err := prompts.ReadFile("prompts/schema.json")
	if err != nil {
		return "", err
	}
	schemaPath = filepath.Join(runDir, "schema.json")
	return schemaPath, os.WriteFile(schemaPath, schema, 0o600)
}

func agentDefinition(st stage, docs documents, input, fileList string) (string, error) {
	parts := []string{agentFrontmatter}
	for _, name := range st.prompts {
		text, err := prompts.ReadFile("prompts/" + name)
		if err != nil {
			return "", err
		}
		parts = append(parts, string(text))
	}

	var info strings.Builder
	info.WriteString("## 이번 검토\n")
	fmt.Fprintf(&info, "- 프로젝트 루트: %s\n", docs.projectRoot)
	if docs.target != "" {
		fmt.Fprintf(&info, "- 검토할 문서: %s\n", docs.target)
		if len(docs.references) == 0 {
			info.WriteString("- 대조할 문서: 없음\n")
		} else {
			info.WriteString("- 대조할 문서:\n")
		}
		for _, path := range docs.references {
			fmt.Fprintf(&info, "  - %s\n", path)
		}
	}
	fmt.Fprintf(&info, "- 파일 목록: %s\n", fileList)
	parts = append(parts, info.String())
	if input != "" {
		parts = append(parts, input)
	}
	return strings.Join(parts, "\n"), nil
}

// agyRun은 agy를 한 번 실행한 결과다. failure가 비어 있지 않으면 agy가 성공으로 끝나지 못한 이유다.
type agyRun struct {
	stdout  string
	stderr  string
	failure string
}

func runAgy(ctx context.Context, runDir, schemaPath, projectRoot string) agyRun {
	cmd := exec.Command("agy",
		"--agent", agentName,
		"--add-dir", projectRoot,
		"--output-format", "json",
		"--json-schema", schemaPath,
		"--print-timeout", "11m",
		"-p", agyPrompt,
	)
	cmd.Dir = runDir

	ctx, cancel := context.WithTimeout(ctx, agyLimit)
	defer cancel()
	stdout, stderr, err := runCommand(ctx, cmd)
	out := agyRun{stdout: stdout, stderr: stderr}
	var exitErr *exec.ExitError
	switch {
	case err == nil:
	case errors.Is(err, context.DeadlineExceeded):
		out.failure = fmt.Sprintf("시간 초과: agy가 %g분 안에 끝나지 않아 종료했다", agyLimit.Minutes())
	case errors.Is(err, exec.ErrNotFound):
		out.failure = fmt.Sprintf("agy를 찾을 수 없다: %v", err)
	case errors.As(err, &exitErr) && exitErr.ExitCode() >= 0:
		out.failure = fmt.Sprintf("agy가 exit code %d로 끝났다", exitErr.ExitCode())
	case errors.As(err, &exitErr):
		out.failure = fmt.Sprintf("agy가 비정상으로 끝났다: %v", exitErr)
	default:
		out.failure = fmt.Sprintf("agy를 실행하지 못했다: %v", err)
	}
	return out
}
