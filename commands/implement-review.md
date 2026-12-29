---
description: Review a feature's implement.md against its spec.md and design.md with agy (read-only). Use only when the user, or a command the user ran, asks for an agy review.
argument-hint: <feature-dir>
allowed-tools:
  - Bash(go run -C "${CLAUDE_PLUGIN_ROOT}/scripts" *)
  - PowerShell(go run -C "${CLAUDE_PLUGIN_ROOT}/scripts" *)
---

인자: `$ARGUMENTS`

## 검토 실행
```
go run -C "${CLAUDE_PLUGIN_ROOT}/scripts" . implement "${CLAUDE_PROJECT_DIR}" "<feature-dir>"
```

- 인자가 비었으면 실행하지 않고, 사용법 `/agy:implement-review <feature-dir>`과 `<feature-dir>`에 `features/` 바로 아래 폴더의 이름이나 경로를 적는다는 것을 알리고 끝낸다.
- 인자가 있으면 바깥 따옴표를 뗀 전체를 `<feature-dir>`에 넣는다.
- 실행 승인을 묻지 않도록, 실행하는 명령 전체를 `<feature-dir>` 말고는 위와 똑같이 쓴다.
- Bash 도구로, 없으면 PowerShell 도구로 실행한다.
- `run_in_background: true`와 `timeout: 1200000`을 준다.
- 검토를 시작했다고 알린다.

## 결과 알리기
- 실행이 끝나면 출력 파일을 읽고, 내용을 요약하지 않고 그 턴의 마지막 답변에 모두 쓴다.
- 물을 것은 `AskUserQuestion` 대신 같은 답변 끝에 글로 묻는다.
  질문 창이 떠 있는 동안에는 앞에 쓴 글이 보이지 않을 수 있기 때문이다.
- `VERDICT: FAIL`이면 고칠지 묻는다.
- 사용자가 고치라고 답하기 전에는 문서를 고치지 않는다.
- `VERDICT: NEEDS_CLARIFICATION`이면 프로젝트 문서에서 답을 찾고, 찾지 못한 질문의 답을 사용자에게 묻는다.
- `VERDICT:`로 시작하는 줄이 없으면 검토하지 못했다고 알린다.
- 판정을 짐작하거나 문서를 직접 검토해 대신하지 않는다.

## 다시 실행
Bash
```
go run -C "${CLAUDE_PLUGIN_ROOT}/scripts" . implement "${CLAUDE_PROJECT_DIR}" "<feature-dir>" --input <<'AGY_REVIEW_INPUT_END'
<입력>
AGY_REVIEW_INPUT_END
```
PowerShell
```
@'
<입력>
'@ | go run -C "${CLAUDE_PLUGIN_ROOT}/scripts" . implement "${CLAUDE_PROJECT_DIR}" "<feature-dir>" --input
```

- 아래 두 경우에는 몇 번째든 `검토 실행`과 같은 방법으로 명령만 위로 바꿔 다시 실행하고, 그 밖에는 다시 실행하지 않는다.
  - `FAIL` 뒤에 사용자가 고치라고 한 지적대로 문서를 고쳤다.
  - `NEEDS_CLARIFICATION`의 모든 질문에 답이 모였다.
- `<입력>`에는 아래 이름을 `##` 제목으로 쓴 절을 넣고, 내용이 없는 절은 뺀다.
  - `직전 지적`: 이번에 고친 지적 전부
  - `고친 위치`: `직전 지적` 때문에 고친 곳
  - `그대로 두기로 한 지적`: 커맨드를 부른 뒤 지금까지 나온 지적 중 사용자가 고치라고 하지 않은 것 전부.
    지적마다 위치와 문제를 적고, 사용자가 이유를 말했으면 이유도 적는다.
  - `질문과 답`: 커맨드를 부른 뒤 지금까지 나온 질문과 답 전부
- 질문에 답해 다시 실행할 때는 바로 앞 실행에 넘긴 나머지 절을 그대로 넣는다.
- `<입력>`에서 `AGY_REVIEW_INPUT_END`나 `'@`로 시작하는 줄은 앞에 공백 한 칸을 넣는다.
  그대로 두면 입력이 거기서 끝나고 남은 줄이 셸 명령으로 실행되기 때문이다.
- 사용자가 커맨드를 새로 부르면 앞에서 쌓은 입력을 버리고 `검토 실행`부터 한다.
