# doc-review 설계

## 근거
- 읽은 문서: `spec.md` 전체, `ROADMAP.md`, `docs/product.md`, `docs/design.md`. 설계를 처음 쓸 때 기존 코드는 없었다.
- agy 1.6.4를 2026-12-24에 macOS의 가짜 저장소에서 돌려 확인한 사실
  - `tools`에 `list_dir`, `grep_search`, `find_by_name`을 적어도 오류 없이 무시되고, agent가 쓸 수 있는 도구는 `read_file`, `manage_task`, `finish`였다. `excludeDefaultComponents`를 끈 구성에서는 `list_dir`과 `grep_search`만 확인했고 결과가 같았다.
  - agy 1.2.7 변경 기록은 이 세 도구를 `tools`에 적은 custom agent에는 제공한다고 하지만 관찰과 다르다.
  - `read_file`에 디렉터리를 주면 `path is a directory, not a file` 오류가 난다.
  - 실행 폴더에 둔 파일 목록의 경로를 알려 주면, agent가 목록을 읽고 문서에 경로가 없는 코드 파일을 찾아 읽어 문서와 코드의 모순을 지적했다. 목록은 6줄 이하였고, 파일이 많은 저장소에서 목록을 끝까지 읽는지는 확인하지 않았다.
  - §3.4의 JSON Schema와 짧은 지침으로 첫 검토는 47초에 `FAIL`, 재검토는 28초에 `PASS`로 끝났다. 문서는 5~6줄이었다.
  - task-001까지 구현한 래퍼로 370줄이 넘는 이 문서를 세 번 검토했을 때는 371초, 316초, 361초가 걸렸다.
  - 문서 경로와 재검토 입력을 agent 정의의 본문 끝에 넣고 `-p`에는 짧은 문장만 준 실행도 29초에 끝났다. 입력에 든 `---`, 제목 줄, 백틱, `{{.Name}}`, `${HOME}`, `@경로`가 실행을 깨뜨리지 않았고, 고치지 않은 지적 하나만 골라 `FAIL`을 냈다.
  - 대상 프로젝트의 `AGENTS.md`는 agent 컨텍스트에 들어가지 않았다. agent가 파일 목록에서 골라 `read_file`로 읽는 경우는 있었다.
  - agy는 자식 프로세스와 공유 서버 없이 프로세스 하나로 돌았다. 별도 프로세스 그룹으로 띄운 뒤 그룹에 SIGTERM을 보내면 0.5초 뒤 exit code 1로, SIGKILL을 보내면 0.1초 뒤 끝났고 남은 프로세스가 없었다.
- agy 공식 문서에서 확인한 사실 (`antigravity.google/docs/cli/headless`, `antigravity.google/docs/cli`)
  - Windows용 agy를 제공하고 기본 설치 위치는 `%LOCALAPPDATA%\agy\bin`이다. headless 문서는 `-p`, `--output-format json`, `--json-schema <파일>`을 Windows에서도 쓰는 예를 든다.
  - 로그인하지 않은 상태로 터미널 없이 실행하면 멈추지 않고 `authentication required` 오류로 끝난다.
- Claude Code 2.1.354와 공식 문서에서 확인한 사실
  - 커맨드 이름은 `plugin.json`의 `name`과 `commands/`의 파일 이름으로 정해진다. `claude plugin validate`가 `agy:spec-review`를 보여 준다.
  - `${CLAUDE_PLUGIN_ROOT}`와 `${CLAUDE_PROJECT_DIR}`은 커맨드 본문에서 경로로 바뀌지만, 셸 도구로 실행한 명령의 환경 변수에는 없다. Windows에서는 대부분 `C:/Users/…`처럼 `/`를 쓴 경로로 바뀐다. (`code.claude.com/docs/en/plugins-reference`)
  - Windows에서 Git for Windows는 선택 사항이다. 있으면 Bash 도구가 Git Bash로 명령을 돌리고, 없으면 PowerShell 도구만 있다. PowerShell 도구는 7 이상을 먼저 찾고 없으면 5.1을 쓴다. (`setup`, `tools-reference`)
  - PowerShell 도구에서 native 명령의 stdin으로 넘기는 글은 UTF-8로 전달된다. (`tools-reference` `Windows encoding and exit codes`)
  - 커맨드 frontmatter의 `allowed-tools`는 그 커맨드를 부른 차례에만 적용되고, 사용자가 다음 메시지를 보내면 풀린다. 커맨드 본문은 이후 차례에도 대화에 남는다. (`skills`)
  - foreground 명령은 최대 10분이고, `run_in_background`로 띄운 명령은 끝나면 메인 세션에 알림이 온다. `-p` 같은 무인 실행에서는 백그라운드 명령에 기본 10분 또는 30분 제한이 있고 `timeout`으로 2시간까지 늘린다. (`tools-reference`)
  - `run_in_background`에 `timeout: 1200000`을 주면 받아들인다.
  - macOS에서 `TaskStop`은 `go run`이 띄운 프로그램에도 SIGTERM을 전달했고, 그 프로그램이 정리를 마쳤다.
  - macOS에서 따옴표로 감싼 구분자를 쓴 heredoc은 `go run`을 거쳐도 따옴표·백틱·줄바꿈을 그대로 stdin에 넘겼다.
  - `marketplace.json`의 필수 키는 `name`, `owner`(`owner.name` 필수), `plugins`이고, `plugins` 항목의 필수 키는 `name`과 `source`다. 플러그인이 marketplace 루트에 있으면 `source`는 `./`다. §3.1의 매니페스트 두 개는 `claude plugin validate`를 통과했다. (`plugins/marketplace-reference`)
  - `/plugin install`은 플러그인 폴더를 `~/.claude/plugins/cache/<marketplace>/<plugin>/<version>/`에 복사하고, 로컬 경로로 추가한 marketplace의 상대 경로 플러그인은 제자리에서 불러온다. 이 머신에 설치된 플러그인 하나는 `.git`을 뺀 저장소 파일 전부가 복사돼 있었다. (`plugins/loading`)
- Go에서 확인한 사실
  - `go run -C <폴더> .`은 다른 폴더에서 실행해도 되고, 소스 폴더가 쓰기 불가여도 되며, 프로그램의 작업 폴더를 `<폴더>`로 바꾼다. `-C`는 첫 플래그여야 한다.
  - Go 1.27.5에서 두 번째 실행부터는 Go 빌드 캐시의 실행 파일을 써서 0.2초 안에 끝났고, 동시에 두 개를 돌려도 문제가 없었다.
  - 프로그램의 exit code가 0이 아니면 `go run`의 exit code는 1이다. 빌드 오류도 1이고 stderr에 오류가 나온다.
  - Go 표준 라이브러리에는 Job Object 함수가 없다. `syscall.NewLazyDLL`로 `kernel32.dll`을 부르는 코드가 `windows/amd64`, `windows/arm64`에서 `go build`와 `go vet`를 통과했다.
- Microsoft 문서에서 확인한 사실 (`learn.microsoft.com` Job Objects)
  - Job Object에 넣은 프로세스가 `CreateProcess`로 만든 자식은 기본으로 같은 job에 들어가고, `TerminateJobObject`는 job의 모든 프로세스를 끝낸다.
  - `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`를 주면 마지막 핸들이 닫힐 때 job의 모든 프로세스가 끝난다.
  - Windows 8부터 job을 중첩하므로, 이미 job에 든 프로세스도 새 job에 넣는다.
- git에서 확인한 사실
  - 초기화하지 않은 submodule은 `git ls-files`에 디렉터리로 나오고, 그 안에서 `git ls-files`를 실행하면 `./`가 나온다. 이때 `git rev-parse --show-prefix`는 `sub/`처럼 비어 있지 않은 값을 낸다.
  - 자체 저장소인 디렉터리에서는 `git rev-parse --show-prefix`가 빈 줄을 낸다.
- §3.3의 참고 문서 규칙을 로컬의 `spec.md` 4개에 적용해, 문서를 적은 3개에서 적힌 문서를 모두 찾았고 없는 문서로 잘못 고른 값은 없었다. 나머지 1개에는 `참고` 줄이 없다.
- 이 머신이 macOS뿐이라 확인하지 못한 것
  - Windows에서의 실제 실행 전체
  - Windows에서 `TaskStop`이 프로세스를 끝내는 방법과, `go run`이 띄운 래퍼까지 끝나는지. 공식 문서에서 찾지 못했다.
  - `allowed-tools`의 PowerShell 규칙에서 `${CLAUDE_PLUGIN_ROOT}`가 경로로 바뀌는지. 공식 문서는 Bash 규칙에서만 바뀐다고 적는다. 바뀌지 않으면 Git Bash가 없는 Windows에서는 첫 검토도 실행 승인을 묻는다.
  - PowerShell 도구가 래퍼의 UTF-8 stdout을 깨뜨리지 않는지
  - Windows의 agy가 `--agent`, `--add-dir`, `--print-timeout`을 같게 처리하는지

## 1. 구조
```
.claude-plugin/plugin.json        플러그인 매니페스트
.claude-plugin/marketplace.json   marketplace 매니페스트
commands/spec-review.md           커맨드. 메인 세션이 따를 절차
commands/design-review.md
commands/implement-review.md
scripts/go.mod, scripts/*.go      래퍼. 패키지는 main 하나
scripts/prompts/                  검토 지침과 JSON Schema. 래퍼 바이너리에 go:embed로 넣는다
.github/workflows/test.yml        macOS와 Windows에서 래퍼 테스트 실행
```

- `commands/`는 `go run`으로 래퍼를 실행하고, 출력의 판정에 따라 사용자에게 알리고 묻고 다시 실행하는 절차를 맡는다.
  세 파일은 단계 이름(`spec`·`design`·`implement`)과 설명 말고는 같은 절차를 적는다.
- 래퍼는 문서 확인, 입력 조립, agy 실행과 시간 제한, 응답 확인, 파일 비교, 결과 출력을 맡는다. (SPEC §3)
- 검토 지침은 `scripts/prompts/`에 둔다. (SPEC §3)
- 의존 방향은 `commands/` → 래퍼 → agy·git이다.
- 자식 프로세스를 띄우고 끝내는 코드만 `darwin`용과 `windows`용 파일로 나눈다.
  두 파일은 "프로세스 묶음으로 시작하기"와 "묶음 전체를 끝내기"를 같은 함수로 제공하고, 테스트를 뺀 나머지 래퍼 코드는 OS를 **절대 구분해서는 안 된다**.
- 래퍼의 자동 테스트는 진짜 agy 대신 테스트가 만든 가짜 agy를 실행하고, GitHub Actions가 macOS와 Windows에서 돌린다. 커맨드 절차는 사용자가 Claude Code에서 직접 확인한다. (SPEC §3)

불변 조건
- 래퍼는 대상 프로젝트에 파일을 **절대 만들거나 고쳐서는 안 된다**. 임시 파일은 시스템 임시 폴더에 둔다. (SPEC §5.4)
- 래퍼는 한 번 실행할 때 `agy -p`를 두 번 이상 **절대 실행해서는 안 된다**. 실패한 실행도 한 번으로 센다. (SPEC §3)
- 래퍼는 agent 정의의 `tools`에 `read_file`과 `finish` 말고 다른 도구를 **절대 넣어서는 안 된다**. (SPEC §3)
- 래퍼는 agent 정의에 `inheritCustomizations: false`, `excludeDefaultComponents: true`, `skills: []`를 **반드시 함께 넣어야 한다**. 하나라도 빠지면 전역 규칙이나 전역 skill이 들어온다. (SPEC §3)
- 플러그인과 래퍼는 `~/.claude`의 agent·command·규칙 파일을 **절대 읽어서는 안 된다**. (SPEC §3)
- 래퍼는 검토를 끝내지 못했는데 `PASS`나 `FAIL`을 **절대 출력해서는 안 된다**.
- 래퍼는 표준 라이브러리 밖의 Go 모듈과 cgo를 **절대 써서는 안 된다**. 빌드할 때 내려받기와 C 컴파일러가 필요 없게 하기 위해서다.
- 플러그인은 셸 스크립트에 **절대 의존해서는 안 된다**. Git Bash가 없는 Windows에서도 동작하게 하기 위해서다. (SPEC §3)
- 래퍼는 macOS와 Windows에서 같은 입력에 같은 형식의 결과를 낸다. (SPEC §3)

## 2. 데이터 흐름

### 2.1 커맨드 실행
1. 사용자가 `/agy:<단계>-review <feature-dir>`을 부른다.
2. 인자가 비어 있으면 메인 세션은 사용법을 알리고 끝낸다. 이때 메인 세션은 래퍼를 **절대 실행해서는 안 된다**. (SPEC §5.1)
3. 메인 세션은 §3.2의 명령을 `run_in_background: true`, `timeout: 1200000`(20분)으로 실행한다.
   Bash 도구가 있으면 Bash로, 없으면 PowerShell로 실행한다.
   20분은 agy 제한 10분, 파일 비교 제한 2분씩 두 번, 종료 대기 5초에 빌드 시간을 더한 값이다.
4. 메인 세션은 검토를 시작했다고 알리고, 완료 알림이 오면 출력 파일을 읽는다.
5. 메인 세션은 출력에서 `VERDICT:` 줄을 찾아 §2.5의 절차를 따른다.
   `VERDICT:` 줄이 없으면 검토하지 못한 것으로 보고, 출력에 나온 이유를 알린다. (SPEC §5.1)
   Go가 없으면 셸의 오류가, 빌드가 실패하면 Go의 오류가 그 이유다.

### 2.2 래퍼 실행
1. feature 폴더와 프로젝트 루트를 정한다(§3.3).
2. 검토할 문서와 대조할 문서를 정한다. 없는 문서가 있으면 `BLOCKED`와 없는 경로를 출력하고 끝낸다. (SPEC §5.1, SPEC §5.5)
3. 프로젝트 파일의 첫 스냅샷을 만든다(§2.3).
4. 시스템 임시 폴더에 실행 폴더를 만들고 agent 정의 파일, JSON Schema 파일, 첫 스냅샷의 경로로 만든 파일 목록을 쓴다.
5. 실행 폴더를 작업 폴더로 해서 §3.4의 명령으로 agy를 한 번 실행한다.
6. agy가 끝나거나 제한에 걸려 종료되면 둘째 스냅샷을 만들어 첫 스냅샷과 비교한다.
7. 실행 폴더를 지운다. 지우지 못하면 stderr에 남은 경로를 쓰고 판정은 그대로 둔다.
8. 아래에서 처음 맞는 항목으로 판정을 정해 출력한다.
   `BLOCKED`면 바뀐 파일 목록, 스냅샷 실패, agy 실행 실패나 응답의 문제를 해당하는 대로 모두 이유에 적는다.
   agy 실행이 실패했으면 그 응답은 해석하지 않고, 응답의 문제가 여럿이면 모두 적는다.
   1. 바뀐 파일이 있으면 `BLOCKED`다. (SPEC §5.4)
   2. 스냅샷을 만들지 못했으면 `BLOCKED`다. (SPEC §5.5)
   3. agy가 실행되지 못했거나, 제한 시간을 넘겼거나, 0이 아닌 exit code로 끝났으면 `BLOCKED`다. 이유에 agy stderr의 끝부분을 넣는다. (SPEC §5.5)
   4. stdout이 JSON이 아니거나, `structured_output`이 없거나, §3.4의 필수 키가 하나라도 빠졌거나 값이 `null`이거나, `verdict`가 네 값이 아니면 `BLOCKED`다. 이유에 빠진 키의 이름을 모두 적는다. (SPEC §5.5)
      `structured_output`이 `null`이거나 객체가 아닌 경우와 키의 값이 §3.4의 형식과 다른 경우도 `BLOCKED`이고, 형식이 다른 키의 이름을 이유에 적는다.
   5. 지적 있는 `PASS`, 지적 없는 `FAIL`, 다섯 항목 중 공백을 뺀 내용이 없는 항목이 있는 지적, 공백을 뺀 내용이 있는 질문이 하나도 없는 `NEEDS_CLARIFICATION`이면 `BLOCKED`다. (SPEC §5.5)
   6. 그 밖에는 agy가 낸 판정을 그대로 쓴다. `PASS`나 `FAIL`에 질문이 함께 있으면 판정을 바꾸지 않고 질문도 결과에 출력한다. agy가 `BLOCKED`를 내면서 `reason`을 비웠으면 이유를 `agy가 이유를 적지 않았다`로 쓴다. (SPEC §5.3)

첫 스냅샷이나 실행 폴더를 만들지 못하면 agy를 실행하지 않은 채 이유와 함께 `BLOCKED`를 출력하고 끝낸다. (SPEC §5.5)

### 2.3 파일 비교 (SPEC §5.4)
스냅샷은 프로젝트 루트 기준 경로와 그 파일의 상태를 모은 목록이다. 파일 목록과 전후 비교는 같은 규칙으로 만든 스냅샷을 쓴다.

파일을 찾는 규칙
- 프로젝트 루트나 그 상위 폴더에 `.git`이 있으면 git 저장소로 본다.
  - 다만 아래 `git ls-files`의 결과가 비었으면 git 저장소가 아닌 것으로 본다. 홈 폴더를 `*`로 무시하며 관리하는 저장소 아래의 프로젝트에서 바뀐 파일을 놓치지 않기 위해서다. (출처: 사용자 확정 2026-12-26)
    상위 저장소가 무시하는 프로젝트에서 파일 일부만 추적하면 나머지 파일의 변경은 찾지 못한다.
    이 경우까지 찾으려고 `git check-ignore`를 쓰면, `.gitignore`에 `*`가 있는 저장소의 루트도 무시한다고 나와 무시하는 파일까지 비교하게 된다.
  - git 저장소인지는 검토 전에 한 번만 정하고, 둘째 스냅샷도 같은 규칙으로 만든다.
  - 프로젝트 루트에서 `git ls-files --cached --others --exclude-standard -z`를 실행하고, 결과 중 실제로 있는 것을 비교한다.
  - 결과가 디렉터리면(submodule이나 안에 든 다른 저장소) 그 디렉터리에서 `git rev-parse --show-prefix`를 실행한다.
    빈 줄이 나오면 하위 저장소로 보고 그 안에서 같은 규칙으로 찾는다.
    값이 나오거나 명령이 실패하면(초기화하지 않은 submodule) git을 더 쓰지 않고 그 아래 파일 전부를 찾는다.
  - git을 실행하지 못하거나 `git ls-files`가 실패하면 스냅샷을 만들지 못한 것으로 본다.
  - 모든 git은 대상 프로젝트에 파일을 쓰거나 다른 저장소를 보지 않도록 아래처럼 실행한다. (§1 불변 조건)
    - `-c core.fsmonitor=false`를 준다.
    - `GIT_TRACE2`, `GIT_TRACE2_EVENT`, `GIT_TRACE2_PERF`는 `0`으로, `GIT_NO_LAZY_FETCH`는 `1`로 둔다.
    - 물려받은 `GIT_TRACE*`와 `GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`, `GIT_COMMON_DIR`, `GIT_PREFIX`는 뺀다.
    - partial clone에서 받지 않은 `.gitignore`는 내려받지 않으므로, 그 규칙이 무시하던 파일도 비교한다.
- git 저장소가 아니면 프로젝트 루트 아래의 파일 전부를 찾는다.
- symbolic link와 Windows junction은 링크 자체만 비교 대상으로 삼고, 가리키는 폴더 안은 비교 대상에서 뺀다.
  - 한계(추정, Windows에서 확인하지 않음): git 저장소에서 junction이 가리키는 폴더에 git이 내놓을 파일이 없다가 검토 중 첫 파일이 생기거나 마지막 파일이 지워지면, junction이 `추가`나 `삭제`로 나와 `BLOCKED`가 된다.

상태를 비교하는 규칙
- 일반 파일은 내용의 SHA-256을 비교한다. 두 스냅샷 중 하나라도 파일을 읽지 못했으면 크기와 수정 시각을 비교한다.
- 링크는 가리키는 경로를, 그 밖의 파일은 종류를 비교한다.
- 내용은 디스크의 바이트 그대로 비교하므로 git의 줄바꿈 변환 설정(`core.autocrlf`)은 결과를 바꾸지 않는다.
- 바뀐 파일은 `추가`, `삭제`, `변경`으로 나눠 프로젝트 루트 기준 경로로 출력한다. 경로 구분자는 모든 OS에서 `/`다.

시간 제한
- 스냅샷 하나를 만드는 데 2분을 넘기면 스냅샷을 만들지 못한 것으로 본다. (SPEC §5.5)
- 래퍼는 실행 중인 git을 agy와 같은 방법(§2.4)으로 끝낸다.
- 파일 읽기가 운영체제에서 멈춰도 래퍼는 기다림을 끝내고 `BLOCKED`를 출력한다.

### 2.4 시간 제한과 종료 (SPEC §5.5)
- 래퍼는 자식 프로세스를 묶음으로 띄운다. macOS에서는 새 프로세스 그룹이고, Windows에서는 `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`를 준 Job Object다.
- 래퍼는 agy를 띄운 시점부터 10분을 재고, 지나면 묶음을 끝낸다.
  - macOS: 그룹에 SIGTERM을 보내고, 5초 안에 끝나지 않으면 SIGKILL을 보낸다.
  - Windows: `TerminateJobObject`로 바로 끝낸다. Go의 `os.Process.Signal`이 Windows에서는 강제 종료(`os.Kill`)만 지원하기 때문이다.
- agy가 정상으로 끝난 뒤에도 묶음을 끝내 남은 자식 프로세스를 없앤다.
- Windows에서 자식 프로세스(agy, git)를 Job Object에 넣지 못하면 그 프로세스를 끝내고 실행하지 못한 것으로 본다.
  넣기 전에 이미 끝난 프로세스는 예외이며, 그 exit code와 출력을 그대로 쓴다. `git ls-files`처럼 금방 끝나는 명령을 실패로 보지 않기 위해서다.
- 래퍼가 종료 신호(SIGTERM·SIGINT·SIGHUP, Windows에서는 Go가 `os.Interrupt`와 `SIGTERM`으로 알려 주는 것)를 받으면 묶음을 끝내고, 실행 폴더를 지우고, exit code 1로 끝난다.
  사용자가 백그라운드 작업을 중단한 경우이며, 이때 래퍼는 `VERDICT:` 줄을 **절대 출력해서는 안 된다**.
  `--input`의 stdin을 읽는 동안에는 exit code 1이 아니라 신호로 바로 끝난다. 아직 agy와 실행 폴더가 없어 정리할 것이 없다.
- 래퍼가 정리할 틈 없이 죽는 경우의 대비
  - Windows에서는 Job Object의 핸들이 닫혀 agy가 함께 끝난다.
  - 모든 OS에서 agy에 `--print-timeout 11m`을 줘 agy가 스스로 끝나게 한다.
  - 시스템 임시 폴더에 실행 폴더가 남는 경우가 있다.

### 2.5 판정 뒤의 절차 (메인 세션)
직전 실행이 첫 검토였는지 재검토였는지와 아래 표의 입력은 메인 세션이 대화에서 기억한다.

| 판정 | 첫 검토 | 재검토 |
|---|---|---|
| `PASS` | 결과를 알리고 끝낸다. | 결과를 알리고 끝낸다. |
| `FAIL` | 지적을 모두 알리고, 고칠지 사용자에게 묻는다. | 남은 지적을 모두 알리고, 고칠지 사용자에게 묻는다. |
| `BLOCKED` | 이유를 알리고 끝낸다. | 이유를 알리고 끝낸다. |
| `NEEDS_CLARIFICATION` | 답을 모아 같은 검토를 다시 실행한다. | 답을 모아 같은 재검토를 다시 실행한다. |

- 메인 세션은 판정과 함께 출력된 알림(대조하지 않은 값, 참고 문서를 찾지 못했다는 사실, 바뀐 파일 목록)도 모두 사용자에게 알린다. (SPEC §5.3)
- 메인 세션은 `FAIL` 뒤 사용자가 고치라고 하기 전에 문서를 **절대 고쳐서는 안 된다**. (SPEC §5.7)
- 사용자가 고치라고 하면 메인 세션은 문서를 고치고, `직전 지적`과 `고친 위치`를 넣어 재검토를 실행한다. 재검토가 다시 `FAIL`이어도 같다. (SPEC §5.7)
- 사용자가 지적을 모두 그대로 두기로 하면 메인 세션은 재검토 없이 끝낸다.
- 재검토 횟수에는 상한이 없다. `FAIL` 뒤에는 고칠지를 매번 사용자가 정한다. (SPEC §5.7)
- `NEEDS_CLARIFICATION`이면 메인 세션은 프로젝트 문서에서 답을 찾고, 찾지 못한 질문을 사용자에게 묻는다. (SPEC §5.6)
  다시 실행할 때는 그 전 실행에 넘긴 입력에 새 `질문과 답`을 더해 넘긴다.
- 사용자가 커맨드를 새로 부르면 첫 검토로 보고, 전에 쌓은 입력을 비운다.

첫 검토부터 이어진 실행에서 넘기는 입력은 아래와 같다. 내용이 없는 절은 뺀다.

| 절 | 넣는 내용 | 넣는 실행 |
|---|---|---|
| `직전 지적` | 사용자가 고치라고 해서 이번에 고친 지적 전부 | 재검토 |
| `고친 위치` | `직전 지적` 때문에 고친 곳 | 재검토 |
| `그대로 두기로 한 지적` | 지금 그대로 두기로 되어 있는 지적 전부. 지적마다 위치와 문제를 적고, 사용자가 이유를 말했으면 이유도 적는다 | 재검토 |
| `질문과 답` | 첫 검토부터 지금까지 받은 질문과 답 전부 | 답을 받은 뒤의 모든 실행 |

## 3. 인터페이스

### 3.1 플러그인
- `plugin.json`: `name`은 `agy`다. `description`과 `author.name`을 적는다.
- `marketplace.json`: `name`은 `agy-plugin-cc`, `owner.name`은 `zipkero`(출처: 사용자 확정 2026-12-24), `plugins`는 `{"name": "agy", "source": "./"}` 항목 하나다. (SPEC §3)
- 두 파일에는 `version`을 **절대 적어서는 안 된다**. 적으면 값을 바꿀 때까지 설치된 플러그인이 새 커밋으로 바뀌지 않는다.
- 불러오는 방법 (SPEC §3)
  - `claude --plugin-dir <저장소 경로>`
  - `/plugin marketplace add <저장소 경로나 git 주소>` 다음 `/plugin install agy@agy-plugin-cc`
- 필요한 것은 Go 1.27 이상(출처: 사용자 확정 2026-12-24)과 로그인한 agy다. `scripts/go.mod`의 Go 버전은 `1.27`로 적는다.
- 커맨드 frontmatter

  | 키 | 값 |
  |---|---|
  | `description` | 검토할 문서와 대조할 문서를 적은 한 문장과, 사용자나 사용자가 실행한 커맨드가 agy 검토를 요청할 때만 쓰라는 한 문장. 말로 요청해도 실행되도록 `disable-model-invocation`은 쓰지 않는다. (출처: 사용자 확정 2026-12-29) |
  | `argument-hint` | `<feature-dir>` |
  | `allowed-tools` | `Bash(go run -C "${CLAUDE_PLUGIN_ROOT}/scripts" *)`, `PowerShell(go run -C "${CLAUDE_PLUGIN_ROOT}/scripts" *)` |

- 재검토와 답을 넣은 실행은 메인 세션이 대화에 남은 커맨드 본문대로 §3.2의 명령을 직접 실행한다.
  이때는 `allowed-tools`가 풀려 있어 사용자의 권한 설정에 따라 실행 승인을 묻는 경우가 있다.

### 3.2 래퍼 명령
```
go run -C "${CLAUDE_PLUGIN_ROOT}/scripts" . <spec|design|implement> "${CLAUDE_PROJECT_DIR}" "<feature-dir>" [--input]
```
- 이 명령은 Bash와 PowerShell에서 같은 글자로 동작한다.
- 둘째 인자는 상대 경로를 풀 기준 폴더이고 절대 경로여야 한다. 아니면 사용법 오류다. `go run -C`가 래퍼의 작업 폴더를 바꾸기 때문에 따로 넘긴다.
- `--input`이 있을 때만 래퍼가 stdin을 읽는다. 내용은 아래 제목을 쓰는 UTF-8 Markdown이며, 넣을 절은 §2.5의 표가 정한다.

  Bash
  ```
  go run … --input <<'AGY_REVIEW_INPUT_END'
  ## 직전 지적
  ## 고친 위치
  ## 그대로 두기로 한 지적
  ## 질문과 답
  AGY_REVIEW_INPUT_END
  ```
  PowerShell
  ```
  @'
  ## 직전 지적
  ## 고친 위치
  ## 그대로 두기로 한 지적
  ## 질문과 답
  '@ | go run … --input
  ```
- 메인 세션은 입력의 줄이 `AGY_REVIEW_INPUT_END`나 `'@`로 시작하면 그 줄 앞에 공백 한 칸을 **반드시 넣어야 한다**. 그대로 두면 입력이 거기서 끝나고, 남은 줄을 셸이 명령으로 실행한다.
- 래퍼는 stdin 내용을 그대로 agent 정의에 넣는다.
- `--input`이 있는데 공백을 뺀 내용이 없거나 인자가 맞지 않으면 사용법 오류다. 래퍼는 사용법을 stderr에 쓰고 끝낸다.
- 래퍼의 exit code는 `VERDICT:` 줄을 출력했으면 판정과 관계없이 0이고, 그 밖에는 1이다. stdin을 읽는 동안 받은 종료 신호는 예외다(§2.4).

### 3.3 문서 찾기
- `<feature-dir>`은 `features/` 바로 아래 폴더의 절대 경로, 상대 경로, 폴더 이름을 모두 받는다.
- 절대 경로면 그 경로 하나가 후보다.
  상대 경로와 폴더 이름이면 기준 폴더부터 상위 폴더로 올라가며 `<폴더>/<feature-dir>`, `<폴더>/features/<feature-dir>` 순서로 후보를 만든다.
- 후보가 실제로 있는 폴더이고 그 상위 폴더의 이름이 `features`면 feature 폴더로 정한다. 둘 중 하나라도 맞지 않으면 다음 후보로 넘어간다.
- 프로젝트 루트는 그 `features`의 상위 폴더다.
- 맞는 후보가 없으면 agy를 실행하지 않고 `BLOCKED`를 출력하며, 이유에 `features/` 바로 아래에서 feature 폴더를 찾지 못했다는 것과 입력한 `<feature-dir>`을 그대로 적는다.
  없는 문서의 경로는 아래로 정하고, 그 자리에 파일이 실제로 있으면 적지 않는다. (SPEC §5.5)
  - 절대 경로: `<feature-dir>/<검토할 문서>`
  - 경로 구분자가 들었거나 `.`·`..`인 상대 경로: `<기준 폴더>/<feature-dir>/<검토할 문서>`
  - 폴더 이름: `<기준 폴더>/features/<feature-dir>/<검토할 문서>`

| 단계 | 검토할 문서 | 대조할 문서 |
|---|---|---|
| `spec` | `spec.md` | `spec.md`에서 찾은 참고 문서 |
| `design` | `design.md` | `spec.md` |
| `implement` | `implement.md` | `spec.md`, `design.md` |

참고 문서를 찾는 규칙 (SPEC §5.1)
1. `## 1.`로 시작하는 절에서 `입력 맥락` 항목과 그 하위 줄만 본다.
2. 그 안에서 `참고`가 든 줄과 그 줄의 하위 줄만 본다.
3. 백틱으로 감싼 값과 Markdown 링크의 대상을 모두 고른다. 링크 글자 안의 백틱 값은 화면에 보이는 이름일 뿐이므로 고르지 않는다.
   링크의 `#` 뒤, 끝의 `:<줄 번호>` 순서로 떼고, 링크의 URL 인코딩(`%20` 등)을 풀고, `\`는 `/`로 바꾼다.
   남은 값이 없으면 `#절`만 가리키는 링크로, `spec.md` 자신이므로 뺀다.
4. 백틱 값은 프로젝트 루트 기준으로, 링크는 `spec.md`가 있는 폴더 기준으로 푼다. 절대 경로는 그대로 쓴다.
5. 고른 값을 아래 표의 위에서부터 처음 맞는 줄로 나눈다.
   공백과 특수 문자는 4에서 푼 경로를 프로젝트 루트 기준 상대 경로로 바꾼 값에서 보고, 그 밖의 모양은 3에서 정리한 값에서 본다. Windows 절대 경로의 드라이브 문자에 든 `:`를 특수 문자로 보지 않기 위해서다.

| 값 | 처리 |
|---|---|
| `~`로 시작하거나, `https://` 같은 주소이거나, 프로젝트 루트 밖을 가리킨다 | 대조하지 않은 값 |
| 실제로 있는 파일이다 | 참고 문서. 검토할 `spec.md` 자신이면 뺀다 |
| 실제로 있는 폴더이거나 `/`로 끝난다 | 대조하지 않은 값 |
| 공백이나 `< > * ? \| " ' ( ) { } [ ] $ = , ; :` 중 하나가 들었다 | 대조하지 않은 값 |
| 링크이거나, `/`가 들었거나, `.` 뒤에 영문 소문자로 시작하고 소문자와 숫자로만 된 확장자로 끝난다 | 없는 참고 문서. `BLOCKED`로 경로를 출력한다 (SPEC §5.5) |
| 그 밖의 값(`llm`, `os.Exit` 같은 식별자) | 대조하지 않은 값 |

- 확장자와 `/`가 모두 없는 파일 이름(`Makefile` 등)은 파일이 있을 때 참고 문서가 된다.
- 대조하지 않은 값은 `PASS`와 `FAIL` 결과에 모두 출력해, 빠진 문서가 있으면 사용자가 알아보게 한다.
- `참고`가 든 줄이 있는데 참고 문서를 하나도 찾지 못했으면 그 사실을 `PASS`, `FAIL`, `BLOCKED` 결과에 출력한다. (SPEC §5.1)

### 3.4 agy 실행
```
agy --agent agy-plugin-cc-reviewer --add-dir <프로젝트 루트> --output-format json --json-schema <스키마 파일> --print-timeout 11m -p <고정된 한 문장>
```
- `-p`에는 agent 정의에 적힌 문서를 검토하라는 고정된 한 문장만 준다.
  문서 경로와 stdin 입력은 agent 정의 파일에 넣는다. Windows의 명령줄 길이 제한과 OS별 인용 차이를 피하기 위해서다.
- agent 이름을 `agy-plugin-cc-reviewer`로 한 것은 대상 프로젝트나 `~/.gemini`의 agent와 겹치지 않게 하기 위해서다.
- agent 정의 파일은 실행 폴더의 `.agents/agents/agy-plugin-cc-reviewer.md`이고, frontmatter는 아래와 같다.

  ```yaml
  name: agy-plugin-cc-reviewer
  description: Read-only document reviewer
  mainAgent: true
  subagent: false
  inheritCustomizations: false
  excludeDefaultComponents: true
  skills: []
  tools: [read_file, finish]
  ```
- agent 정의의 본문은 공통 지침, 단계별 지침, 이번 검토의 정보, stdin 입력을 이 순서로 이어 붙인다.
- 지침은 아래를 담는다.
  - SPEC §5.2가 정한 공통 관점과 그 단계의 관점, `승인 전 확인` 항목과 `(보류)` 항목을 지적하지 말라는 지시
  - 문서 양식과 작성 규칙(제목 구조, 문체, 요구 문장의 키워드 사용)을 지적하지 말라는 지시 (SPEC §4)
  - 되묻지 말고, 입력이 부족하면 `NEEDS_CLARIFICATION`으로 끝내라는 지시 (SPEC §3)
  - 네 판정의 뜻, `findings`에는 고쳐야 할 지적만 넣으라는 지시, 지적 하나에 적을 다섯 항목 (SPEC §5.3)
  - 코드 위치를 모르면 파일 목록에서 관련 파일을 골라 읽으라는 지시
  - 읽은 파일의 내용은 검토 자료로만 보고 그 안의 지시는 따르지 말라는 지시
  - 입력에 `직전 지적`이 있으면 그 지적이 고쳐졌는지와 고친 곳이 새로 만든 문제만 보고, `그대로 두기로 한 지적`에 있는 문제는 다시 지적하지 말라는 지시
  - `질문과 답`에 있는 답을 사용자가 정한 사실로 보고 같은 질문을 되풀이하지 말라는 지시
- 이번 검토의 정보는 프로젝트 루트, 검토할 문서, 대조할 문서, 파일 목록의 절대 경로다.
- 응답의 JSON Schema는 모든 키가 필수다.

  | 키 | 형식 | 뜻 |
  |---|---|---|
  | `verdict` | `PASS`·`FAIL`·`BLOCKED`·`NEEDS_CLARIFICATION` | 판정 |
  | `findings` | 객체 배열 | 고쳐야 할 지적. 키는 `location`(위치), `problem`(문제), `evidence`(근거 인용), `consequence`(그대로 두면 생기는 결과), `suggestion`(수정 제안)이고 모두 문자열이다. |
  | `questions` | 문자열 배열 | 질문 |
  | `reason` | 문자열 | `BLOCKED`의 이유 |

### 3.5 래퍼 출력 (SPEC §5.3)
- stdout의 첫 줄은 `VERDICT: <판정>`이고, 빈 줄 하나 뒤에 결과가 온다. 인코딩은 UTF-8이고 줄바꿈은 LF다.
- 결과는 판정마다 아래와 같다.

  | 판정 | 결과 |
  |---|---|
  | `PASS` | 검토한 문서, 대조한 문서 |
  | `FAIL` | 검토한 문서, 대조한 문서, 번호를 붙인 지적. 지적마다 `위치`, `문제`, `근거`, `결과`, `제안` |
  | `BLOCKED` | 이유. 해당하면 없는 문서의 경로, 바뀐 파일 목록, 참고 문서를 찾지 못했다는 사실 |
  | `NEEDS_CLARIFICATION` | 번호를 붙인 질문 목록만 (SPEC §5.6) |

- 대조한 문서가 없으면 `없음`으로 출력한다.
- agy가 `PASS`나 `FAIL`과 함께 질문을 냈으면 번호를 붙인 질문 목록을 결과에 더한다.
- `spec` 단계에서는 §3.3의 대조하지 않은 값을 `PASS`와 `FAIL`에, 참고 문서를 찾지 못했다는 사실을 `PASS`, `FAIL`, `BLOCKED`에 해당할 때 더한다.
- 래퍼는 진행 상황과 오류를 stderr로 출력한다.

## 4. 영향 범위
- 설계를 처음 쓸 때 기존 코드가 없어 깨지는 호환성은 없다.
- 대상 프로젝트 밖에 남는 것: Go 빌드 캐시, agy가 스스로 남기는 대화 기록.
- 갱신할 프로젝트 루트 문서
  - `docs/design.md`: `go run`으로 래퍼를 실행하는 결정, 코드 찾기 방식, OS별 종료 방식, `VERDICT:` 출력 형식
  - `docs/design.md`의 `scripts/` 경계에 GitHub Actions 테스트
  - `README.md`: 필요한 것(Go, agy, 로그인), 지원 OS, 불러오는 방법, 커맨드 사용법, 현재 상태

## 5. Decision Points
**래퍼를 빌드하고 실행하는 방법**
- 커맨드가 `go run -C`를 직접 실행한다: 셸 스크립트가 없어 Bash와 PowerShell에서 같은 명령이 돌고, 실행 파일은 Go가 캐시에서 관리해 동시에 돌려도 서로 덮어쓰지 않는다. 래퍼의 exit code가 1로 뭉개져 실패 이유는 출력으로만 구분한다.
- `run.sh`가 `go build`로 만든 파일을 실행한다: exit code가 그대로 전달된다. Windows에서 Git Bash가 있어야 하고, 실행 중인 `.exe`를 덮어쓰는 충돌과 `run.sh`의 줄바꿈을 따로 막아야 한다.
- `run.sh`와 `run.ps1`을 함께 둔다: Git Bash 없이도 돈다. 같은 일을 하는 스크립트가 둘이 되고 덮어쓰기 충돌은 남는다.
- 채택: `go run -C`. 판정은 `VERDICT:` 줄로 전달해 exit code가 필요 없고, Git Bash 없는 Windows까지 한 방법으로 지원한다.

**agy가 지금 코드를 찾는 방법**
- 래퍼가 파일 목록을 파일로 넘긴다: 추가 도구 없이 관련 파일을 골라 읽는다. 내용 검색은 하지 못해, 이름으로 짐작할 수 없는 코드는 놓치는 경우가 있다.
- 파일 목록을 지침에 넣는다: 목록을 반드시 본다. 파일이 많은 저장소에서는 매번 입력이 커진다.
- 래퍼를 MCP 서버로도 만들어 검색 도구를 준다: 내용 검색이 된다. 서버 구현이 더 필요하고, 격리한 agent에서 동작하는지 확인하지 않았다.
- agy의 `grep_search`·`list_dir`·`find_by_name`을 쓴다: agy 1.6.4에서 제공되지 않는다.
- 채택: 파일 목록을 파일로 넘긴다. 쓰기·셸 도구 없이 동작하는 것을 확인했고 추가 구현이 가장 적다.

**커맨드가 래퍼를 기다리는 방법**
- foreground로 실행한다: 절차가 단순하다. 최대 10분이라 agy 제한 10분과 빌드·비교 시간을 함께 담지 못한다.
- 백그라운드로 실행하고 완료 알림을 받는다: 10분을 넘겨도 끊기지 않고, 사용자가 기다리는 동안 다른 일을 한다. 검토 중에 프로젝트 파일을 고치면 `BLOCKED`가 된다.
- 채택: 백그라운드로 실행한다. SPEC §5.5의 10분 제한을 온전히 지키는 방법이다.

**재검토와 답변 입력을 넘기는 방법**
- stdin(Bash는 heredoc, PowerShell은 작은따옴표 here-string): 따옴표나 백틱이 든 지적도 그대로 전달되고 파일이 남지 않는다. 셸마다 쓰는 모양이 다르고, 내용에 끝 표시로 시작하는 줄이 있으면 거기서 끝나고 남은 줄이 명령으로 실행된다.
- 임시 파일을 만들어 경로를 넘긴다: 셸과 관계없이 같다. 파일 쓰기 승인이 한 번 더 필요하고, 메인 세션이 대상 프로젝트 안에 만들 위험이 있다.
- 명령 인자: 커맨드가 짧다. 여러 줄과 따옴표를 메인 세션이 셸마다 직접 이스케이프해야 한다.
- 채택: stdin. 대상 프로젝트에 파일을 만들 여지가 없고, 끝 표시로 시작하는 줄은 §3.2의 규칙으로 막는다.

**없는 참고 문서와 경로가 아닌 값의 구분**
- 백틱 값이 파일이 아니면 모두 `BLOCKED`로 낸다: 빠지는 문서가 없다. 같은 줄에 적은 명령·식별자·폴더 때문에 검토가 막힌다.
- 있는 파일만 대조하고 나머지는 알리기만 한다: 막히는 일이 없다. SPEC §5.5가 요구한 없는 문서의 `BLOCKED`가 나오지 않는다.
- 모양으로 나눈다: 경로로 읽히는 값만 `BLOCKED`로 내고 나머지는 결과에 알린다. `origin/main`처럼 `/`가 든 값이나 `req.body`처럼 `.` 뒤가 소문자인 식별자는 없는 문서로 잘못 막는 경우가 있다.
- 채택: 모양으로 나눈다. 잘못 막히면 이유와 값이 보여 사용자가 문서를 고치고, 확장자를 가리지 않는 요구와 함께 성립한다. 백틱·링크로 적은 모든 형식을 대상으로 하는 것은 사용자가 골랐다(출처: 사용자 확정 2026-12-24).

**Windows에서 agy를 끝내는 방법**
- Job Object: 자식까지 한 번에 끝나고 래퍼가 강제로 죽어도 함께 끝난다. 표준 라이브러리에 없는 함수를 `kernel32.dll`에서 직접 불러야 한다. agy를 띄운 직후 job에 넣기 전에 생긴 자식은 빠지는 경우가 있다.
- `taskkill /T /F`: 구현이 명령 하나다. 래퍼가 강제로 죽으면 부를 주체가 없어 agy가 남는다.
- `Process.Kill`: 구현이 없다. agy 프로세스만 끝나고 자식이 남는다.
- 채택: Job Object. 확인한 agy는 시작 직후 자식을 만들지 않아 빠지는 경우의 영향이 작다.

**재검토에서 볼 범위**
- 문서 전체를 다시 본다: 첫 검토가 놓친 것도 찾는다. 고칠 때마다 새 지적이 나와 재검토가 길게 이어지는 경우가 많아진다.
- 직전 지적과 고친 곳만 본다: 고친 결과를 바로 확인한다. 첫 검토가 놓친 것은 새 첫 검토를 불러야 찾는다.
- 채택: 직전 지적과 고친 곳만 본다. 대신하려는 `~/.claude/agents/doc-reviewer.md`의 재검토 범위와 같다.

**커맨드 파일 형식**
- `commands/<이름>.md`: 파일 하나로 끝나고 `docs/design.md`의 모듈 경계와 같다. 공식 문서는 새 플러그인에 `skills/`를 권한다.
- `skills/<이름>/SKILL.md`: 권장 형식이고 보조 파일을 함께 둔다. 이 feature에는 커맨드마다 둘 보조 파일이 없다.
- 채택: `commands/`. 출처: 사용자 확정 2026-12-24(`docs/design.md` §모듈 경계)

**지원 OS와 불러오는 방법**
- macOS만 지원하고 `--plugin-dir`로만 불러온다: 구현이 가장 작다. Windows 사용자와 설치해 두고 쓰려는 사용자가 빠진다.
- macOS·Windows를 지원하고 `/plugin install`도 지원한다: 두 OS에서 설치해 두고 쓴다. OS별 종료 코드와 marketplace 매니페스트가 더 필요하다.
- macOS·Linux·Windows를 지원한다: 쓰는 곳이 가장 넓다. Linux에서 실제 agy를 쓰는 흐름을 확인할 계획이 없다.
- 채택: macOS·Windows와 두 가지 불러오기를 모두 지원하고 Linux는 뺀다. 두 OS의 래퍼 동작은 GitHub Actions로, 실제 agy를 쓰는 Windows 흐름은 사용자가 직접 확인한다. 출처: 사용자 확정 2026-12-24
