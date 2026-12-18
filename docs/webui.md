# Web GUI 가이드

> `gez` / `gez web` — 브라우저 기반 Git GUI (GitKraken / SourceTree 스타일)

## 실행

```bash
gez                    # 기본값 — 브라우저 자동 실행 (포트 7777)
gez web                # 동일 (명시적)
gez gui                # 동일 (alias)
gez --port 8080        # 포트 변경
gez --no-browser       # 서버만 실행 (브라우저 열지 않음)
gez --host 0.0.0.0     # 외부 접속 허용 (주의: 같은 네트워크에서 접속 가능)
gez --browse-root ~/projects   # 폴더 탐색·저장소 전환 범위 제한
gez --token <값>       # 고정 토큰 사용 (환경변수 GEZ_TOKEN 도 가능)
```

브라우저가 자동으로 열리며 `http://127.0.0.1:7777/?token=…` 에 접속됩니다.

### 보안

Web GUI는 git 명령과 등록된 빌드 스크립트를 실행할 수 있으므로 다음과 같이 보호됩니다.

| 보호 | 내용 |
|---|---|
| 접속 범위 | 기본 `127.0.0.1` 바인딩 — 이 PC에서만 접속. `--host` 지정 시에만 외부 허용 (시작 시 경고) |
| 세션 토큰 | 실행마다 랜덤 토큰 발급. 터미널에 출력된 `?token=` 주소로 첫 접속 시 쿠키(HttpOnly, SameSite=Strict)로 교환되고 주소창에서 토큰이 제거됨 |
| CSRF 방어 | POST/DELETE는 같은 출처(Origin, Sec-Fetch-Site)에서 온 `application/json` 요청만 허용 |
| DNS rebinding 방어 | loopback 바인딩 시 Host 헤더가 `127.0.0.1` / `localhost` / `[::1]` 가 아니면 거부 |
| 명령 실행 제한 | `/api/run`은 등록된 커스텀 명령과 Commands 탭의 gez 명령만 실행. 임의 셸·git 인자 실행 불가 |
| 탐색 범위 | `--browse-root` 지정 시 폴더 탐색과 `?dir=` 전환을 해당 경로 이하로 제한 (`..`, 심볼릭 링크 이탈 차단) |
| 보안 헤더 | CSP, `X-Frame-Options: DENY`, `nosniff`, `Referrer-Policy: no-referrer` |

토큰 주소를 다른 사람과 공유하지 마세요. 브라우저 쿠키가 지워졌다면 터미널에 출력된 주소로 다시 접속하거나 gez를 재실행하세요.

---

## 화면 구성

```
┌─ Header ─────────────────────────────────────────────────────────────┐
│  ⎔ gez  [ ⎇ main ↑1 ]  [ repo-name ▾ ]   Undo  Fetch  Pull  Push  ↺ │
├─ Tabs ────────────────────────────────────────────────────────────────┤
│  Changes(3)  History  Branches  Tags  Stash  Commands  Graph  Workspace│
├─ Content ─────────────────────────────────────────────────────────────┤
│  (선택된 탭 내용)                                                      │
└───────────────────────────────────────────────────────────────────────┘
```

### 헤더 버튼

| 버튼 | 동작 |
|------|------|
| `⎇ branch ▾` | 브랜치 전환 팝업 |
| `repo-name ▾` | 저장소 전환 (폴더 브라우저) |
| `↑n / ↓n` | ahead/behind 커밋 수 |
| `↩ Undo` | 마지막 git 작업 취소 |
| `↓ Fetch` | `git fetch --all --prune` |
| `⇓ Pull` | Pull (merge/rebase 선택) |
| `⇑ Push` | `git push` |
| `↺` | 새로고침 (Ctrl+R) |
| `?` | 키보드 단축키 도움말 |
| 자동새로고침 점 | 30초마다 자동 새로고침 토글 |

---

## 탭별 기능

### Changes 탭

파일 스테이징, diff 확인, 커밋까지 한 화면에서 처리합니다.

```
┌─ Unstaged ──┬─ Diff ──────────────────┬─ Commit ────────────────────┐
│ M main.go   │ @@ -10,3 +10,5 @@       │                             │
│ A auth.go   │  func main() {          │  커밋 메시지 입력...         │
├─ Staged ────┤ +  log.Println("ok")   │                             │
│ M utils.go  │ +  setup()             │  [Amend last]               │
├─ Stash(1) ──┤  }                     │  ┌────────────────────────┐  │
│ stash@{0}   │                         │  │     Auto-Stage + Commit│  │
└─────────────┴─────────────────────────┴──┴────────────────────────┘
```

**파일 우클릭 메뉴**

| 메뉴 | 동작 |
|------|------|
| Stage / Unstage | 스테이지 토글 |
| Discard ⚠ | 변경사항 폐기 |
| 에디터로 열기 / 기본 앱으로 열기 / 폴더 열기 | 작업 트리 파일 열기 (아래 "에디터 연동") |
| .gitignore에 추가 | untracked 파일만: 이 파일(`/경로`) · 확장자(`*.log`) · 상위 폴더(`/dir/`) |
| Blame | 줄별 작성자 보기 |
| File History | 파일별 커밋 히스토리 |

**diff 보기**
- `공백 무시` · `단어 강조` · `Unified / Split` 전환 (설정은 브라우저에 저장)
- **줄 단위 stage**: 변경 줄(+/-)을 클릭해 선택, `Shift+클릭`으로 범위 선택 → 상단 `+ 선택 줄 Stage` (staged diff에서는 `↓ 선택 줄 Unstage`). hunk 전체는 hunk 헤더의 버튼
- 공백 무시 중에는 hunk·줄 단위 stage를 쓸 수 없습니다 (`-w` diff는 patch로 되돌려 적용할 수 없음)
- **이미지 diff**: png·jpg·gif·webp·svg 등은 변경 전/후를 `나란히` 또는 `오버레이`(투명도 슬라이더)로 비교

**커밋 폼**

| 요소 | 동작 |
|------|------|
| 🕘 | 최근 커밋 메시지 30개 중 골라 재사용 |
| 📋 | `commit.template`(또는 `~/.gitmessage`) 내용 삽입 — `#` 주석 줄 제외. 템플릿이 있을 때만 표시 |
| 👥 | 공동 작성자 선택 → 메시지 끝에 `Co-authored-by: 이름 <이메일>` 추가. 목록에 없으면 `Name <email>` 입력 후 Enter |
| 린트 | 제목 50자 권장 / 72자 초과 오류, 제목·본문 사이 빈 줄, 제목 끝 마침표, 본문 72자 줄바꿈, Conventional Commits 형식(`type(scope): 설명`) — 최근 커밋 대부분이 Conventional이면 형식을 지키지 않은 제목도 경고 |
| Amend | 마지막 커밋 수정. 메시지가 비어 있으면 마지막 커밋 메시지를 불러옴 |
| 🔏 서명 | 이번 커밋 서명 여부 (`-S` / `--no-gpg-sign`). 기본값은 `commit.gpgsign`, 서명 키가 없으면 비활성 |
| ⚙ | 서명 설정: SSH / GPG, 키 선택(`~/.ssh/*.pub`, `gpg --list-secret-keys`), 자동 서명, 이 저장소/전역 |
| `Ctrl+Enter` | 커밋 |

staged 파일이 없으면 모든 변경을 stage한 뒤 커밋합니다.

**커밋 전 검사** — 커밋 직전에 staged 내용을 검사해 아래가 있으면 확인을 받습니다.
- 큰 파일: 기본 5 MB 이상 (`git config gez.largeFileThreshold 20m`으로 변경). Git LFS `track` 명령을 안내
- 비밀정보: `.env`·`id_rsa`·`*.pem` 같은 파일명, 추가된 줄의 AWS·GitHub·GitLab·Slack·Google·Stripe·Anthropic·OpenAI 키, 개인 키, JWT, `password = "..."` 형태의 하드코딩. 미리보기는 앞 4글자만 보이게 가립니다
- 의도한 값이면 그 줄에 `gez:allow-secret` 주석(또는 `pragma: allowlist secret`)을 달면 경고하지 않습니다

**에디터 연동** — `에디터로 열기`가 쓰는 에디터 순서:
1. `git config gez.editor "code --wait"` 처럼 지정한 명령 (`--global` 가능)
2. 환경 변수 `GEZ_EDITOR`
3. PATH에서 찾은 `code` · `cursor` · `codium` · `subl` · `zed` · `idea` · `goland`
4. 없으면 OS 기본 앱 (`$EDITOR`는 터미널 에디터인 경우가 많아 쓰지 않음)

---

### History 탭

커밋 로그, diff, cherry-pick, reset 등을 처리합니다.

커밋 상세에는 서명 상태 배지가 표시됩니다: `✔ 서명 검증됨` · `✔ 서명됨 (신뢰 미확인)` · `⚠ 만료` · `✖ 잘못된 서명` · `🔏 서명됨 (검증 불가)` (SSH 서명은 `gpg.ssh.allowedSignersFile` 설정이 있어야 검증됩니다).

**커밋 우클릭 메뉴**

| 메뉴 | 동작 |
|------|------|
| 🍒 Cherry-pick | 현재 브랜치에 해당 커밋 적용 |
| ↩ Revert | 커밋 되돌리기 (히스토리 유지) |
| Create branch from here | 이 커밋에서 새 브랜치 생성 |
| Reset → soft / mixed / hard ⚠ | HEAD를 이 커밋으로 reset |
| 🏷 Tag here | 이 커밋에 태그 생성 |
| 📋 Copy hash | 짧은 해시 클립보드 복사 |
| Copy full hash | 전체 해시 클립보드 복사 |

---

### Branches 탭

로컬/원격 브랜치 목록, 생성/전환/삭제/merge/rebase를 처리합니다.

**브랜치 우클릭 메뉴**

| 메뉴 | 동작 |
|------|------|
| Switch | 해당 브랜치로 전환 |
| Merge into [current] | 현재 브랜치로 merge |
| Rebase [current] onto this | 현재 브랜치를 이 위로 rebase |
| Rename | 브랜치 이름 변경 |
| Delete ⚠ | 브랜치 삭제 |
| Push tracking | 원격에 push + upstream 설정 |

**현재 브랜치 우클릭 추가 메뉴**

| 메뉴 | 동작 |
|------|------|
| Squash last N commits | 최근 N개 커밋 합치기 |
| Clean untracked files | 추적되지 않는 파일 삭제 |

---

### Graph 탭

전체화면 커밋 그래프 — 모든 브랜치를 시각적으로 확인합니다.

```
[ 필터 검색 ]  [ 브랜치 선택 ▾ ]  [ 최근 200개 ▾ ]  [↺]

● feat: add auth                    ← 커밋 상세
│ abc1234  2시간 전  Kim             ← 해시, 시간, 작성자
● fix: null pointer
│
│ ● refactor: split utils            [🍒 Cherry-pick]  [⎇ Branch here]
│─╯
● merge: pull request #12
```

**필터**
- 텍스트 필터: 메시지, 해시, 작성자로 검색
- 브랜치 필터: 특정 브랜치만 표시
- 커밋 수: 50 / 200 / 500 / 전체

---

### Tags 탭

태그 목록, 생성, 삭제, 원격 push를 처리합니다.

---

### Stash 탭

stash push / pop / drop, stash diff 미리보기를 처리합니다.

---

### Commands 탭

프로젝트 커스텀 명령어와 gez 내장 명령어를 실행합니다.

```
┌─ 명령어 목록 ─────────────────┬─ Output ──────────────────────────────┐
│ Project 커스텀 명령어          │ ▶ build                               │
│ ── 빌드 ──                   │ Compiling...                          │
│   build           ▶          │ ✓ 완료 (exit 0)                       │
│   test            ▶          │                                       │
│ ── 서비스 ──                  │                                       │
│   dev             ▶          │                                       │
│                               │                                       │
│ gez 내장 명령어               │                                       │
│ ── 워크플로우 ──              │                                       │
│   gez commit      ▶          │                                       │
│   gez stats       ▶          │                                       │
│ ── Flow ──                   │                                       │
│   gez flow        ▶          │                                       │
└───────────────────────────────┴───────────────────────────────────────┘
```

**커스텀 명령어 등록**: `gez custom detect` 실행 후 새로고침

---

### Workspace 탭

등록된 모든 프로젝트의 상태를 한눈에 확인하고, 클릭으로 저장소를 전환합니다.

---

## 저장소 전환 (폴더 브라우저)

헤더의 `repo-name ▾` 클릭 시 드롭다운이 열립니다.

```
┌─ repo-name ▾ ─────────────────┐
│ ● gitez           (현재)       │
│   AwsBillings                  │
│   ChatService                  │
│   cloud-billing                │
├────────────────────────────────┤
│ 📁 다른 폴더 선택...            │
└────────────────────────────────┘
```

**"📁 다른 폴더 선택..."** 클릭 시 폴더 브라우저 모달이 열립니다.

```
┌─ 저장소 선택 ─────────────────────────────────────────┐
│ /Users/jiwan/PycharmProjects                          │
│ ┌───────────────────────────────────────────────────┐ │
│ │ ↑  ..                                             │ │
│ │ ⎔  gitez                              [git]       │ │
│ │ ⎔  AwsBillings                        [git]       │ │
│ │ 📁 some-folder                                     │ │
│ └───────────────────────────────────────────────────┘ │
│              [ 취소 ]  [ 이 폴더 선택 ]                │
└───────────────────────────────────────────────────────┘
```

- `⎔` 아이콘: git 저장소
- `📁` 아이콘: 일반 폴더 (탐색용)
- 폴더 클릭으로 하위 디렉토리로 이동
- `↑ ..` 클릭으로 상위 디렉토리로 이동
- 현재 경로가 git 저장소이면 "이 폴더 선택" 버튼 활성화

> 저장소를 전환해도 서버 재시작이 필요 없습니다. 모든 API 요청에 `?dir=` 파라미터가 자동으로 추가됩니다.

---

## 모달 / 다이얼로그

### Rebase
브랜치 우클릭 → "Rebase [current] onto this"

```
┌─ Rebase ──────────────────────────┐
│ 현재 브랜치를 선택한 브랜치 위로    │
│ 재배치합니다.                       │
│                                    │
│ 대상 브랜치: [ develop ▾ ]         │
│                                    │
│         [ 취소 ]  [ Rebase ]       │
└────────────────────────────────────┘
```

### Squash
현재 브랜치 우클릭 → "Squash last N commits"

```
┌─ Squash Commits ──────────────────┐
│ 최근 N개의 커밋을 하나로 합칩니다.  │
│                                    │
│ 커밋 수 (N): [ 2 ]                 │
│ 새 커밋 메시지:                     │
│ ┌────────────────────────────────┐ │
│ │ feat: combined message         │ │
│ └────────────────────────────────┘ │
│         [ 취소 ]  [ Squash ]       │
└────────────────────────────────────┘
```

### Clean
현재 브랜치 우클릭 → "Clean untracked files"

```
┌─ Clean Untracked Files ───────────┐
│ ⚠ 삭제된 파일은 되돌릴 수 없습니다. │
│                                    │
│ [x] 디렉토리도 삭제 (-d)           │
│                                    │
│ 삭제 예정:                         │
│ ┌────────────────────────────────┐ │
│ │ Would remove dist/             │ │
│ │ Would remove *.log             │ │
│ └────────────────────────────────┘ │
│      [ 취소 ]  [ Clean 실행 ⚠ ]   │
└────────────────────────────────────┘
```

---

## 키보드 단축키

| 단축키 | 동작 |
|--------|------|
| `Ctrl+R` | 새로고침 |
| `Ctrl+Enter` | 커밋 (Changes 탭) |
| `Esc` | 모달 닫기 |
| `?` | 단축키 도움말 |
| `j` / `↓` | 다음 커밋 (History/Graph 탭) |
| `k` / `↑` | 이전 커밋 (History/Graph 탭) |
| 우클릭 | 컨텍스트 메뉴 (파일/커밋/브랜치) |

---

## VSCode 연동

gez 커스텀 명령어를 VSCode 태스크로 내보낼 수 있습니다.

```bash
# 각 프로젝트에서 실행
cd ~/my-project
gez custom detect   # Makefile / package.json 등 자동 감지
gez vscode          # .vscode/tasks.json 생성
```

생성된 `tasks.json` 예시:

```json
{
  "version": "2.0.0",
  "tasks": [
    {
      "label": "build",
      "type": "shell",
      "command": "make build",
      "group": { "kind": "build", "isDefault": true }
    },
    {
      "label": "test",
      "type": "shell",
      "command": "make test",
      "group": "test"
    },
    {
      "label": "gez: Open Web GUI",
      "type": "shell",
      "command": "gez web"
    }
  ]
}
```

**VSCode에서 실행:**
- `Ctrl+Shift+B` — 기본 build 태스크 즉시 실행
- `Ctrl+Shift+P` → `Tasks: Run Task` — 전체 목록에서 선택

---

## API 엔드포인트 레퍼런스

### 기본

| 메서드 | 경로 | 설명 |
|--------|------|------|
| GET | `/api/status` | 브랜치, 파일 상태, ahead/behind |
| GET | `/api/branches` | 로컬/원격 브랜치 목록 |
| GET | `/api/commits` | 커밋 로그 (`?n=200`) |
| GET | `/api/diff` | 파일 diff (`?path=`, `?staged=`, `?hash=`, `?ws=1` 공백 무시) |
| GET | `/api/blob` | 이미지 파일 내용 (`?path=`, `?rev=` 비움=작업 트리 / `:`=index / 리비전) |

### 파일 작업

| 메서드 | 경로 | 설명 |
|--------|------|------|
| POST | `/api/stage` | 파일 stage (`{path}`) |
| POST | `/api/unstage` | 파일 unstage |
| POST | `/api/discard` | 변경사항 폐기 |
| POST | `/api/stage/hunk` | hunk·줄 단위 stage (`{patch, unstage?}`) |
| POST | `/api/gitignore` | `.gitignore`에 패턴 추가 (`{pattern}`) |
| POST | `/api/open` | 파일 열기 (`{path, mode: editor\|system\|folder, line?}`) |

### 커밋 & 히스토리

| 메서드 | 경로 | 설명 |
|--------|------|------|
| POST | `/api/commit` | 커밋 (`{message, amend?, sign?}`) |
| GET | `/api/commit/check` | 커밋 전 검사: 큰 파일 · 비밀정보 |
| GET | `/api/commit/messages` | 최근 커밋 메시지 |
| GET | `/api/commit-template` | 커밋 템플릿 |
| GET | `/api/authors` | 공동 작성자 후보 |
| GET / POST | `/api/signing` | 서명 설정 조회 / 저장 (`{format, key, enabled, scope}`) |
| POST | `/api/cherry-pick` | cherry-pick (`{hash}`) |
| POST | `/api/revert` | revert (`{hash}`) |
| POST | `/api/reset-to` | reset (`{hash, mode}`) |
| POST | `/api/undo` | 마지막 작업 취소 |
| POST | `/api/squash` | N개 커밋 합치기 (`{n, message}`) |
| GET | `/api/commit/{hash}` | 커밋 상세 (서명 상태 `signature` 포함) |

### 브랜치

| 메서드 | 경로 | 설명 |
|--------|------|------|
| POST | `/api/branch/switch` | 브랜치 전환 (`{name}`) |
| POST | `/api/branch/create` | 브랜치 생성 |
| DELETE | `/api/branch` | 브랜치 삭제 |
| POST | `/api/branch/rename` | 브랜치 이름 변경 |
| POST | `/api/branch/from-commit` | 커밋에서 브랜치 생성 (`{name, hash}`) |
| POST | `/api/merge` | merge (`{branch, no_ff?, squash?, message?}`) |
| POST | `/api/rebase` | rebase (`{onto}`) |

### 원격

| 메서드 | 경로 | 설명 |
|--------|------|------|
| POST | `/api/fetch` | fetch (SSE 스트리밍) |
| POST | `/api/pull` | pull (`{rebase?}`) (SSE) |
| POST | `/api/push` | push (SSE) |

### 기타

| 메서드 | 경로 | 설명 |
|--------|------|------|
| GET | `/api/stash` | stash 목록 |
| POST | `/api/stash/push` | stash push |
| POST | `/api/stash/pop` | stash pop |
| GET | `/api/blame` | blame (`?path=`) |
| GET | `/api/file/log` | 파일 커밋 히스토리 |
| GET | `/api/tags` | 태그 목록 |
| POST | `/api/tag` | 태그 생성 |
| GET | `/api/workspace` | 워크스페이스 프로젝트 목록 |
| GET | `/api/custom` | 커스텀 명령어 목록 |
| POST | `/api/run` | 명령어 실행 — `type`: `custom`(등록된 이름) / `builtin`(gez-commands 목록과 일치하는 인자만) |
| GET | `/api/stream/{id}` | SSE 스트리밍 출력 |
| POST | `/api/clean` | untracked 파일 정리 (`{force, dirs}`) |
| GET | `/api/repos` | 워크스페이스 저장소 목록 |
| GET | `/api/browse` | 디렉토리 탐색 (`?path=`) |
| GET | `/api/gez-commands` | gez 내장 명령어 목록 |

### 멀티 디렉토리

모든 API에 `?dir=/path/to/repo` 파라미터를 추가하면 서버 기본 디렉토리가 아닌 지정 저장소에서 명령을 실행합니다.

```bash
curl -H "X-Gez-Token: $GEZ_TOKEN" "http://127.0.0.1:7777/api/status?dir=$HOME/projects/backend"
```

### 스크립트에서 호출

모든 API는 토큰이 필요합니다. `gez --token <값>` 또는 `GEZ_TOKEN` 환경변수로 토큰을 고정한 뒤 `X-Gez-Token` 헤더로 보내세요. POST/DELETE는 `Content-Type: application/json`이 필요합니다.

```bash
export GEZ_TOKEN=$(openssl rand -hex 32)
gez --no-browser &
curl -X POST -H "X-Gez-Token: $GEZ_TOKEN" -H "Content-Type: application/json" \
     -d '{}' http://127.0.0.1:7777/api/fetch
```

---

## 커스텀 명령어 연동

### 자동 감지 지원 파일

| 파일 | 감지 방식 |
|------|-----------|
| `Makefile` | `make <target>` |
| `make.ps1` / `run.ps1` | `.\make.ps1 <target>` |
| `package.json` | `npm run <script>` |
| `Taskfile.yml` | `task <task>` |
| `docker-compose.yml` | `docker compose <service>` |
| `Cargo.toml` | `cargo <command>` |
| `go.mod` | `go <command>` |

### 등록 방법

```bash
# 1. 자동 감지 (권장)
gez custom detect

# 2. 수동 추가
gez custom add

# 3. 목록 확인
gez custom ls
```

등록 후 Web GUI Commands 탭 새로고침 시 즉시 반영됩니다.

---

## 워크플로우 예시

### 일반 개발 사이클

1. `gez` → 브라우저 자동 오픈
2. **Changes 탭** → 파일 클릭으로 diff 확인
3. `+` 버튼으로 stage, 커밋 메시지 입력 후 `Auto-Stage + Commit`
4. 헤더 `⇑ Push` 버튼 클릭

### 여러 프로젝트 동시 작업

1. 헤더 `repo-name ▾` 클릭
2. 드롭다운에서 다른 프로젝트 선택 (또는 "📁 다른 폴더 선택...")
3. 서버 재시작 없이 저장소 전환
4. 작업 완료 후 다시 전환

### feature 브랜치 작업

1. **Branches 탭** → 빈 영역 우클릭 → "Create new branch"
2. 작업 후 **History 탭** → 커밋들 확인
3. main 브랜치 우클릭 → "Rebase [current] onto this" (선택사항)
4. 헤더 `⇑ Push` 클릭

### Git Flow 사용

1. **Commands 탭** → gez 내장 명령어 → `gez flow init` 실행
2. 이후 `gez flow feature start`, `gez flow feature finish` 등 클릭 실행
