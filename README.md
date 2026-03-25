# Mattermost Password Helper Plugin

Mattermost 인증 실패 로그를 감시해서, 특정 `msg` 문구가 포함된 로그인 실패가 감지되면 사용자에게 가이드 메일을 하루 1회만 보내는 서버 전용 플러그인입니다.

## 동작 방식

1. 설정된 로그 파일을 tail 방식으로 감시합니다.
2. 새 줄이 들어오면 JSON으로 파싱합니다.
3. `msg` 필드에 설정된 문구가 포함되어 있는지 확인합니다.
4. `username` 필드를 추출합니다.
5. `guide-mail:{username}:{yyyy-mm-dd}` 키로 오늘 이미 발송했는지 확인합니다.
6. 미발송이면 Mattermost 사용자 정보를 조회해 이메일 주소를 찾습니다.
7. 설정된 안내 메시지와 가이드 URL을 포함한 메일을 발송합니다.
8. 발송 이력을 KV Store에 저장해 같은 날 중복 발송을 막습니다.

## 관리자 설정

Mattermost 시스템 콘솔에서 아래 값을 설정할 수 있습니다.

| 키 | 설명 | 기본값 |
| --- | --- | --- |
| `LogFilePath` | 감시할 Mattermost 로그 파일 절대 경로 | `/var/log/gitlab/mattermost/current` |
| `GuideURL` | 메일에 포함할 가이드 문서 URL | 없음, 설정 필수 |
| `GuideMessage` | 메일 본문 안내 메시지 | `로그인 실패가 감지되어 안내 문서를 전달드립니다. 아래 가이드를 확인해 주세요.` |
| `MatchMessageSubstring` | 로그의 `msg` 필드에서 찾을 문구 | `password was incorrect` |

`GuideURL`이 비어 있으면 워처는 자동으로 비활성화되고, 설정이 채워지면 즉시 다시 시작됩니다.

## 메일/중복 방지

- 메일 제목: `계정 로그인 안내`
- 본문: 설정한 안내 메시지 + 설정한 가이드 URL
- 중복 방지 키: `guide-mail:{username}:{yyyy-mm-dd}`
- 실패 처리: 메일 발송 실패 또는 사용자 조회 실패 시 예약 키를 해제해서 다음 로그에서 재시도할 수 있게 했습니다.
- 보관 정책: 발송 이력은 7일 뒤 자동 만료됩니다.

## 빌드

서버 전용 플러그인이므로 Node/NPM 없이 Go만으로 빌드할 수 있습니다.

```powershell
go run .\build\manifest apply
go test ./...
```

멀티 아키텍처 바이너리와 배포용 tar.gz를 만들 때는 기존 번들링 대신 Go 기반 패키저를 사용합니다.

```powershell
go build -buildvcs=false -trimpath -o server/dist/plugin-linux-amd64 ./server
go build -buildvcs=false -trimpath -o server/dist/plugin-linux-arm64 ./server
go build -buildvcs=false -trimpath -o server/dist/plugin-darwin-amd64 ./server
go build -buildvcs=false -trimpath -o server/dist/plugin-darwin-arm64 ./server
go build -buildvcs=false -trimpath -o server/dist/plugin-windows-amd64.exe ./server
go run .\build\packager
```

생성 파일 예시:

```text
dist/com.mattermost.pwdhelper-<version>.tar.gz
```

## 실행 권한 보정

Windows에서 tar.gz를 만들면 리눅스 실행 비트가 사라지는 문제가 자주 생깁니다. 이 저장소의 `build/packager`는 아카이브 안의 `server/dist/*` 파일을 강제로 `0755`로 기록하므로, Linux Mattermost 서버에 업로드했을 때 실행 권한 문제를 줄일 수 있습니다. 또한 `plugin.json`의 `server.executable`에 Linux 기본 실행 파일 경로를 함께 넣어 두어, `server.executables`를 충분히 활용하지 못하는 환경에서도 서버 바이너리를 찾을 수 있게 했습니다.

## 배포

플러그인 업로드가 활성화된 Mattermost 서버라면 `mmctl` 또는 관리 콘솔에서 `dist/com.mattermost.pwdhelper-<version>.tar.gz`를 업로드해 설치하면 됩니다.
