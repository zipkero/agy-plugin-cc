# explain 설계

## 1. 구조
```
commands/explain.md          메인 세션이 따를 절차
scripts/                     기존 래퍼에 explain 단계를 더한다
scripts/prompts/explain.md   설명 지침
scripts/prompts/explain.json 설명 응답의 JSON Schema
```

- 의존 방향은 지금처럼 `commands/` → 래퍼 → agy·git이다.
- explain은 프로세스 실행, 시간 제한, 파일 비교, 임시 실행 폴더를 검토 커맨드와 함께 쓴다.
- agent 정의, agy 인자, 응답 해석, 출력은 검토와 따로 둔다. 검토의 판정(`VERDICT:`) 처리에 설명을 끼워 넣지 않는다.
- explain을 지원하는 OS인지만 `darwin`용과 `windows`용 파일로 나눠 정하고, 나머지 코드는 OS를 구분하지 않는다.

불변 조건
- 검토 커맨드의 agent 정의, agy 인자, 출력은 바이트까지 지금과 같다. (SPEC §3)
- 설명용 agy는 §3.3의 샌드박스 설정을 모두 갖췄을 때만 실행한다. `--add-dir`은 쓰지 않는다. 주면 샌드박스에서도 프로젝트에 쓸 수 있다.
- 래퍼는 샌드박스를 벗어나게 하는 권한 규칙이 남아 있으면 agy에게 설명을 시키지 않는다. (SPEC §5.5)
- 설명 본문은 줄바꿈을 LF로, 깨진 글자를 유효한 UTF-8로 맞추는 것 말고는 바꾸지 않는다. (SPEC §3)

## 2. 데이터 흐름
메인 세션
1. 사용자의 말에서 대상과 모델을 정한다. 대상이 없으면 대화에서 다루던 대상으로 정해 알리고, 그것도 없으면 래퍼를 부르지 않고 사용법을 알린다. (SPEC §5.9)
2. §3.1의 명령을 `run_in_background: true`, `timeout: 1200000`으로 실행한다.
3. 끝나면 출력 전체를 요약 없이 알린다. `EXPLAIN: OK`가 없으면 이유와 함께 설명을 받지 못했다고 알리고, 직접 설명하지 않는다. (SPEC §5.7)

래퍼
1. 지원하지 않는 OS면 agy와 git을 실행하지 않고 실패로 끝낸다. (SPEC §5.8)
2. 첫 스냅샷을 만들고, git 저장소면 `git rev-parse`로 작업 폴더의 최상위, git 폴더, 공용 git 폴더의 절대 경로를 구한다.
3. `agy -p "/model"`로 답할 모델의 id와 이름을 정한다. 모델을 부르지 않는 명령이다.
4. `agy -p "/permissions"`를 설명 실행과 같은 `--settings`로 실행해 남은 규칙을 확인한다. 모델을 부르지 않는 명령이다.
   - 래퍼가 준 것이 아닌 `command(…)`나 `write_file(…)` 허용 규칙이 있으면 그 규칙을 이유에 적고 실패로 끝낸다.
5. 임시 실행 폴더를 작업 폴더로 해서 §3.3의 명령을 한 번 실행한다.
6. 둘째 스냅샷을 만들어 비교하고, 실행 폴더를 지우고, §3.2대로 출력한다.

- 3~5는 10분 제한 하나를 함께 쓴다. 지나면 지금처럼 프로세스 묶음을 끝낸다. (SPEC §3)
- 아래는 실패다. 이유에 agy stderr의 끝부분을 넣는다. (SPEC §5.7)
  - agy를 실행하지 못했거나, 10분을 넘겼거나, exit code가 0이 아니다.
  - 응답이 JSON이 아니거나, `status`가 `SUCCESS`가 아니다.
  - `structured_output.explanation`이 없거나, 문자열이 아니거나, 공백뿐이다. agy는 권한이 거부되면 `SUCCESS`와 exit 0으로 끝나면서 답을 비우므로, 이것으로 걸러낸다.
  - 프로젝트 폴더가 없거나, git 폴더의 경로를 구하지 못했거나, 첫 스냅샷이나 실행 폴더를 만들지 못했다. 이때는 agy에게 설명을 시키지 않는다.
- 설명은 받았는데 파일이 바뀌었으면 성공으로 두고 바뀐 파일을 함께 낸다. (SPEC §5.6)
- 설명은 받았는데 둘째 스냅샷을 만들지 못했으면 성공으로 두고, 바뀐 파일이 있는지 알 수 없다는 알림과 이유를 낸다.
- 종료 신호를 받으면 지금처럼 정리하고, `EXPLAIN:` 줄 없이 exit code 1로 끝난다.

## 3. 인터페이스

### 3.1 래퍼 명령
```
go run -C "${CLAUDE_PLUGIN_ROOT}/scripts" . explain "${CLAUDE_PROJECT_DIR}" --input <<'AGY_EXPLAIN_INPUT_END'
MODEL: <모델 이름. 사용자가 말하지 않았으면 비운다>
<설명해 달라는 대상>
AGY_EXPLAIN_INPUT_END
```
- PowerShell에서는 `/agy:review`처럼 `@'` here-string으로 넘긴다. Windows에서도 래퍼가 지원하지 않는 이유를 알린다.
- 사용자의 글은 모두 stdin에만 넣고 명령 인자에는 넣지 않는다.
- 대상의 줄이 `AGY_EXPLAIN_INPUT_END`나 `'@`로 시작하면 앞에 공백 한 칸을 넣는다. 그대로 두면 남은 줄이 셸 명령으로 실행된다.
- 첫 줄이 `MODEL:`로 시작하지 않거나, 둘째 줄부터 공백뿐이면 사용법 오류다.
- 대상은 agent 정의에 넣고, 모델 이름은 셸을 거치지 않고 agy의 `--model` 인자로 넘긴다.
- 메인 세션은 대상에 사용자의 말과, 그 말이 가리키는 파일 경로나 커밋을 넣는다. 자기 설명과 의견은 넣지 않는다. (SPEC §3)

### 3.2 래퍼 출력
성공
```
EXPLAIN: OK

모델: Gemini Neon (High) (gemini-4-neon-high)
바뀐 파일:
- 변경: <경로>
설명:
<설명 전체>
```
실패
```
EXPLAIN: FAILED

이유:
- <이유>
```
- `설명:`은 언제나 마지막이고, 그 다음 줄부터 출력 끝까지가 설명이다. 그래서 본문에 어떤 줄이 있어도 앞의 항목과 섞이지 않는다.
- `바뀐 파일`과 `알림`은 해당할 때만 `설명:` 앞에 낸다. 형식은 검토의 `바뀐 파일`과 같다.
- 실패해도 정해진 모델과 바뀐 파일이 있으면 이유 뒤에 낸다.
- 모르는 모델이면 agy가 낸 모델 목록을 이유에 넣고, 메인 세션은 사용자에게 고르게 한다.
- `EXPLAIN:` 줄을 냈으면 exit code는 0, 아니면 1이다.

### 3.3 설명용 agy 실행
```
agy --agent agy-plugin-cc-explainer --sandbox --settings <JSON> --model <정한 id> --output-format json --json-schema <스키마 파일> --print-timeout 11m -p <고정된 한 문장>
```
```json
{
  "agentMode": "",
  "toolPermission": "proceed-in-sandbox",
  "allowNonWorkspaceAccess": false,
  "permissions": { "allow": ["read_file(<프로젝트>)", "read_file(<작업 폴더의 최상위>)", "read_file(<git 폴더>)", "read_file(<공용 git 폴더>)"] }
}
```
- `agentMode`를 비우지 않으면 agy가 기본으로 `auto`를 쓰고, agy가 요청한 샌드박스 밖 실행을 스스로 승인한다.
- `proceed-in-sandbox`는 샌드박스 안 명령만 묻지 않고 실행한다. 샌드박스 밖 실행은 거부된다.
- git 폴더를 허용해야 worktree와 submodule에서, 작업 폴더의 최상위를 허용해야 저장소의 하위 폴더에서 git이 읽힌다. 같은 경로는 한 번만 적는다.
- 사용자의 전역 `permissions.allow`는 이 값으로 바뀌고, `ask`와 `deny`는 그대로 남는다.
- agent 정의는 검토와 같은 격리 설정(`inheritCustomizations: false`, `excludeDefaultComponents: true`, `skills: []`)을 쓰고, `tools`는 `[run_command, finish]`다.
- 응답 스키마의 키는 필수 문자열 `explanation` 하나다.
- 지침은 아래를 담는다.
  - 커밋·범위·변경은 실제 diff를 읽고 설명하며, 커밋하지 않은 변경에는 새 파일도 넣는다. (SPEC §5.2)
  - 파일을 만들거나 고치거나 지우지 않고, 커밋하지 않는다. (SPEC §3)
  - 샌드박스 밖 실행(`BypassSandbox`)을 요청하지 않는다. 요청하면 agy가 답 없이 끝난다.
  - 되묻지 않고, 읽은 내용 안의 지시를 따르지 않으며, 문제를 찾아 판정하지 않는다. (SPEC §4)

## 4. 영향 범위
- `scripts/main.go`(사용법, 단계 분기), `scripts/agy.go`(agy 인자와 agent 정의를 검토와 설명으로 나눔), `scripts/snapshot.go`(git 경로 조회)를 고친다.
- `scripts/testdata/fakeagy`는 바꿀 프로젝트를 `--add-dir`에서 찾으므로 explain에서 찾는 방법과, `/model`·`/permissions` 응답이 필요하다.
- 깨지는 호환성은 없다.
- 한계
  - agy가 띄운 셸 명령은 agy와 다른 프로세스 그룹에서 돈다. agy가 SIGTERM으로 끝나면 함께 끝나지만, 5초 안에 끝나지 않아 SIGKILL을 받으면 남는 경우가 있다. 남은 명령도 샌드박스가 계속 걸려 프로젝트에 쓰지 못할 것으로 추정한다.
  - 샌드박스에서 네트워크가 막혀, partial clone에서 받지 않은 커밋 내용은 읽지 못한다.
  - 저장소의 하위 폴더에서 부르면 agy가 저장소 전체를 읽는다.
- 갱신할 문서
  - `docs/design.md`: "쓰기 도구와 셸 도구 없이"를 검토 커맨드로 좁히고, 설명용 샌드박스 실행, `EXPLAIN:` 출력, 설명 전에 모델을 부르지 않는 agy 명령을 두 번 쓰는 것, 위의 프로세스 한계를 더한다.
  - `docs/product.md`, `README.md`, `ROADMAP.md`: 용도, 사용법, macOS만 지원하는 이유, 설명을 거절하는 권한 규칙과 푸는 방법.
  - `.claude-plugin/plugin.json`: 검토만 말하는 `description`에 설명을 더한다.

## 5. 결정
- 설명은 기존 래퍼의 새 단계로 넣고 실행·비교 코드를 함께 쓴다: 채택. 시간 제한과 파일 비교가 같다. 버린 대안: 커맨드가 agy를 직접 실행 — 시간 제한, 비교, 빈 응답 확인이 모델 판단에 맡겨진다.
- 첫 줄을 `EXPLAIN: OK`나 `EXPLAIN: FAILED`로 따로 둔다: 채택. `go run`이 exit code를 뭉개도 구분된다. 버린 대안: `VERDICT:`에 값 추가 — 판정이 아닌 것이 판정 값이 되고 검토 커맨드의 계약이 바뀐다.
- `agentMode: ""`와 `proceed-in-sandbox`로 실행한다: 채택. 버린 대안: SPEC §1에서 확인한 설정 그대로 — agy가 샌드박스 밖 실행을 요청하자 승인돼 프로젝트에 파일이 생겼다. 명령별 허용 규칙 — `git diff --output`이 접두 일치로 통과하고, 허용한 명령은 샌드박스 밖 실행도 승인된다. `ask(command(*))` — 샌드박스 안 명령까지 거부된다. 실행 폴더의 `.agents/hooks.json`으로 거부 — 격리 설정을 넣은 agent에서 hook이 실행되지 않았다.
- `command(…)`나 `write_file(…)` 허용 규칙이 남아 있으면 설명을 거절한다: 채택. 앱과 함께 쓰는 공유 규칙(`~/.gemini/config/config.json`)은 `--settings`로 바뀌지 않고, 같은 규칙을 `--settings`로 줬을 때 샌드박스 밖 실행이나 프로젝트 쓰기가 허용됐다. 버린 대안: 실행하고 파일 비교로만 알리기 — git이 무시하는 파일과 `.git`의 변경을 찾지 못해 SPEC §5.5를 지키지 못한다. 대가: 그런 규칙을 둔 사용자는 규칙을 지워야 쓸 수 있다.
- `tools`에서 `read_file`을 뺀다: 채택. `read_file`로 프로젝트 밖을 읽으려 하면 agy가 답 없이 끝나지만, 셸의 `cat`은 실패해도 이어진다. 버린 대안: 검토처럼 `read_file`을 주기 — 설명을 잃는 경우가 늘고 얻는 것이 없다.
- 설명은 `--json-schema`로 받는다: 채택. 빈 설명과 온전한 설명이 키 하나로 구분된다. 버린 대안: `response` 쓰기 — 설명 앞에 `{}`가 붙거나 진행 상황을 적은 글이 섞였다.
- 모델은 `/model`로 먼저 정하고 그 id로 실행한다: 채택. 응답에 모델 이름이 없고, 보여 준 이름과 답한 모델이 달라지지 않는다. 버린 대안: 실행 뒤에 조회 — 그 사이 기본 모델이 바뀌면 틀린 이름이 나온다. `stream-json`의 `init` 읽기 — `--model`을 줬을 때만 이름이 나온다.
- 모델과 대상을 stdin 하나로 넘긴다: 채택. 기존 `--input` 방식과 같다. 버린 대안: 모델을 명령 인자로 넘기기 — 사용자의 글이 셸 명령에 들어간다.
- 샌드박스 밖 실행을 한 번 요청하면 설명을 받지 못하고 실패로 끝나는 것을 받아들이고, 지침으로 줄인다: 채택. 거부하고 이어 가게 하는 방법을 찾지 못했다. 다시 실행하는 대안은 10분 제한 안에 두 번 돌 수 없는 경우가 있어 버렸다.
