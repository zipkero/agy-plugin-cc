---
description: Explain code, a system, commits, or uncommitted changes in this project with agy (read-only, macOS only). Use only when the user, or a command the user ran, asks for an explanation from agy.
argument-hint: "[target]"
allowed-tools:
  - Bash(go run -C "${CLAUDE_PLUGIN_ROOT}/scripts" *)
  - PowerShell(go run -C "${CLAUDE_PLUGIN_ROOT}/scripts" *)
---

요청: `$ARGUMENTS`

## 넘길 것
- `MODEL:`에는 사용자가 말한 모델 이름을 적고, 말하지 않았으면 비운다.
- 대상에는 사용자의 말과 그 말이 가리키는 파일이나 커밋만 적고, 네 설명과 의견은 넣지 않는다.
- 대상이 없으면 대화에서 다루던 대상으로 정해 알리고, 그것도 없으면 실행하지 않고 사용법 `/agy:explain [대상]`을 알린다.

## 실행
Bash
```
go run -C "${CLAUDE_PLUGIN_ROOT}/scripts" . explain "${CLAUDE_PROJECT_DIR}" --input <<'AGY_EXPLAIN_INPUT_END'
MODEL: <모델>
<대상>
AGY_EXPLAIN_INPUT_END
```
PowerShell
```
@'
MODEL: <모델>
<대상>
'@ | go run -C "${CLAUDE_PLUGIN_ROOT}/scripts" . explain "${CLAUDE_PROJECT_DIR}" --input
```

- `<대상>`에서 `AGY_EXPLAIN_INPUT_END`나 `'@`로 시작하는 줄은 앞에 공백 한 칸을 넣는다.
  그대로 두면 입력이 거기서 끝나고 남은 줄이 셸 명령으로 실행되기 때문이다.
- 실행 승인을 묻지 않도록, 실행하는 명령 전체를 `<모델>`과 `<대상>` 말고는 위와 똑같이 쓴다.
- Bash 도구로, 없으면 PowerShell 도구로 실행한다.
- `run_in_background: true`와 `timeout: 1200000`을 준다.

## 결과 알리기
- 출력 전체를 요약하거나 고치지 않고 마지막 답변에 쓴다.
- `EXPLAIN: OK`가 없으면 설명을 받지 못했다고 이유와 함께 알리고, 직접 설명해 대신하지 않는다.
- 이유가 모르는 모델이면 이유에 나온 목록에서 사용자에게 고르게 하고, 고른 모델로 다시 실행한다.
