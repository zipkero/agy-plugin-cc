---
description: Review what was decided in this conversation against the project with agy (read-only). Use only when the user, or a command the user ran, asks for an agy review.
argument-hint: "[request]"
allowed-tools:
  - Bash(go run -C "${CLAUDE_PLUGIN_ROOT}/scripts" *)
  - PowerShell(go run -C "${CLAUDE_PLUGIN_ROOT}/scripts" *)
---

요청: `$ARGUMENTS`

## 검토 내용 쓰기
- 요청이 가리키는 대화 내용을 검토하고, 요청이 비었으면 대화에서 가장 최근에 정한 내용을 검토한다.
- 정한 것은 사용자가 직접 말했거나, 네 제안을 사용자가 받아들인 결정이다.
- 검토할 정한 것이 없으면 실행하지 않고, 사용법 `/agy:review [요청]`과 요청에 대화에서 검토받을 내용을 적는다는 것을 알리고 끝낸다.
- 아래 이름을 `##` 제목으로 쓴 절로 검토 내용을 쓰고, 내용이 없는 절은 뺀다.
  - `목적`: 사용자가 이루려는 것
  - `정한 것`: 번호를 붙인 결정과, 사용자가 말한 이유와 조건
  - `아직 정하지 않음`: 사용자가 아직 정하지 않았다고 말한 것
- 사용자가 말했거나 받아들인 것만 쓰고, 네 의견과 그 이유는 넣지 않는다.

## 검토 실행
Bash
```
go run -C "${CLAUDE_PLUGIN_ROOT}/scripts" . review "${CLAUDE_PROJECT_DIR}" --input <<'AGY_REVIEW_INPUT_END'
<입력>
AGY_REVIEW_INPUT_END
```
PowerShell
```
@'
<입력>
'@ | go run -C "${CLAUDE_PLUGIN_ROOT}/scripts" . review "${CLAUDE_PROJECT_DIR}" --input
```

- 첫 검토의 `<입력>`은 검토 내용이다.
- `<입력>`에서 `AGY_REVIEW_INPUT_END`나 `'@`로 시작하는 줄은 앞에 공백 한 칸을 넣는다.
  그대로 두면 입력이 거기서 끝나고 남은 줄이 셸 명령으로 실행되기 때문이다.
- 실행하기 전에 `<입력>` 전체를 사용자에게 그대로 보이고, 승인을 기다리지 않고 실행한다.
- 실행 승인을 묻지 않도록, 실행하는 명령 전체를 `<입력>` 말고는 위와 똑같이 쓴다.
- Bash 도구로, 없으면 PowerShell 도구로 실행한다.
- `run_in_background: true`와 `timeout: 1200000`을 준다.
- 검토를 시작했다고 알린다.

## 결과 알리기
- 실행이 끝나면 출력 파일을 읽고, 내용을 요약하지 않고 그 턴의 마지막 답변에 모두 쓴다.
- 물을 것은 `AskUserQuestion` 대신 같은 답변 끝에 글로 묻는다.
  질문 창이 떠 있는 동안에는 앞에 쓴 글이 보이지 않을 수 있기 때문이다.
- `VERDICT: FAIL`이면 지적마다 결정을 바꿀지 그대로 둘지 묻는다.
- 사용자가 결정을 바꿔도 이 절차에서는 파일을 고치지 않는다.
- `VERDICT: NEEDS_CLARIFICATION`이면 대화에서 사용자가 말한 것과 프로젝트 문서에서 답을 찾고, 찾지 못한 질문의 답을 사용자에게 묻는다.
- `VERDICT:`로 시작하는 줄이 없으면 검토하지 못했다고 알린다.
- 판정을 짐작하거나 정한 것을 직접 검토해 대신하지 않는다.

## 다시 실행
- 아래 두 경우에는 몇 번째든 `검토 실행`대로 다시 실행하고, 그 밖에는 다시 실행하지 않는다.
  - `FAIL` 뒤에 사용자가 결정을 바꿨다.
  - `NEEDS_CLARIFICATION`의 모든 질문에 답이 모였다.
- `<입력>`에는 사용자가 바꾼 결정대로 고친 검토 내용을 넣고, 그 뒤에 아래 이름을 `##` 제목으로 쓴 절을 넣는다.
  내용이 없는 절은 뺀다.
  - `직전 지적`: 커맨드를 부른 뒤 나온 지적 중 이번에 결정을 바꾼 것과 사용자가 아직 답하지 않은 것 전부
  - `바꾼 결정`: `직전 지적` 때문에 바꾼 결정의 전과 후
  - `그대로 두기로 한 지적`: 커맨드를 부른 뒤 나온 지적 중 사용자가 지금 그대로 두기로 한 것 전부.
    지적마다 위치와 문제를 적고, 사용자가 이유를 말했으면 이유도 적는다.
  - `질문과 답`: 커맨드를 부른 뒤 나온 질문과 지금 유효한 답 전부
- 질문에 답해 다시 실행할 때는 바로 앞 실행에 넘긴 `직전 지적`, `바꾼 결정`, `그대로 두기로 한 지적`을 그대로 넣는다.
- 사용자가 커맨드를 새로 부르면 앞에서 쌓은 입력을 버리고 `검토 내용 쓰기`부터 한다.
