# Damda Android

**[APK 다운로드 · v1.0.0 · ARM64 · 54.1 MiB](https://raw.githubusercontent.com/dukong824/damit/downloads/v1.0.0/Damda-Android-1.0.0-arm64.apk)** · [릴리스 안내](https://github.com/dukong824/damit/releases/tag/v1.0.0) · [SHA-256](https://github.com/dukong824/damit/blob/downloads/v1.0.0/SHA256SUMS.txt)

여러 YouTube 링크를 붙여 넣고 동영상 또는 오디오로 저장하는 안드로이드 앱입니다. 윈도우용 Damda의 화면과 Go 다운로드 엔진을 휴대폰에 맞게 옮겼습니다.

| 동영상 | 여러 링크 | 오디오와 다크 모드 |
| --- | --- | --- |
| ![홈 화면](screenshots/Home.png) | ![목록 예시](screenshots/Batch.png) | ![오디오 선택](screenshots/Audio.png) |

## 설치

Android 8.0 이상, **64비트 ARM(arm64-v8a)** 기기용입니다. 최신 Android System WebView 사용을 권장합니다. 파일 관리자로 `Damda-Android-1.0.0-arm64.apk`를 열어 설치하세요. 설치 앱에서 권한을 요청하면 해당 앱의 APK 설치 권한을 허용하고, 설치 후 다시 끌 수 있습니다. Python이나 FFmpeg를 별도로 설치할 필요는 없습니다.

## 사용 방법

1. YouTube 앱에서 **공유 → Damda**를 누르거나, Damda의 **붙여넣기**를 누릅니다. 여러 링크는 줄바꿈, 공백, 쉼표로 나눕니다. 동영상 ID 기준으로 중복을 제외합니다.
2. **동영상** 또는 **오디오만**을 선택합니다. 영상 정보를 확인하면 사용할 수 있는 형식이 표시됩니다.
3. 저장 위치를 확인하고 **다운로드**를 누릅니다. Android 10 이상은 기본적으로 `다운로드/Damda`에 저장합니다. Android 8·9에서는 첫 다운로드 전에 폴더를 선택합니다. **변경**으로 저장 위치를 바꿀 수 있습니다.
4. 저장이 끝나면 해당 줄의 제목을 눌러 파일을 엽니다. 목록을 비워도 저장한 파일은 유지됩니다.

| 모드 | 설정 |
| --- | --- |
| 동영상 | 영상별 최고 화질, 해상도·프레임률·HDR, H.264·H.265·VP9·AV1, AAC·Opus |
| 오디오만 | MP3·AAC(M4A)·Opus·FLAC·WAV, 형식별 음질 또는 원본 유지 |
| 일괄 저장 | 두 건씩 동시 진행, 화질 상한, 목록 전체 취소, 실패 항목 다시 불러오기 |

- 여러 영상을 함께 받으면 선택한 상한 이하에서 영상마다 가장 높은 해상도를 사용합니다. 영상별 선택 결과와 예상 용량은 각 행에서 확인합니다.
- 원본 트랙을 우선 사용합니다. SDR 영상에서는 필요할 때 H.264와 H.265로 변환할 수 있습니다. HDR은 원본 영상 코덱만 지원합니다. 저장 확장자는 조합에 따라 MP4, WebM, MKV로 정해집니다.
- 영상 변환은 시간이 오래 걸리고 기기 온도와 배터리 사용량이 증가할 수 있습니다. 변환 과정의 임시 파일과 최종 파일을 위한 여유 공간을 확보하세요. FLAC이나 WAV로 변환하더라도 기존 압축 과정에서 손실된 음질은 복원되지 않습니다.
- 알림을 허용하면 앱을 다른 화면으로 전환한 뒤에도 진행 중인 작업을 확인하고 취소할 수 있습니다. 앱 강제 종료나 운영체제의 백그라운드 제한으로 작업이 중지될 수 있습니다. 앱을 완전히 닫은 후 작업을 이어받는 기능은 없습니다.

## 지원 범위와 개인정보

본인이 소유하거나 다운로드할 권한이 있는 자료에만 사용하고 서비스 약관을 지켜 주세요. 공개 영상의 단일 링크를 지원합니다. 재생목록 전체 수집, 로그인, 진행 중이거나 예정된 방송, DRM 보호 영상은 지원하지 않습니다. YouTube의 정책 변경, 지역 제한 및 로그인 요구에 따라 일부 링크는 동작하지 않을 수 있습니다.

기기에서 YouTube와 해당 미디어 서버에 직접 연결합니다. 별도의 중계 서버는 없습니다. 선택한 저장 위치 외에 전체 파일 접근 권한을 요청하지 않습니다. 인터페이스는 APK 내부에서 로드하고 썸네일만 외부에서 불러옵니다. 작업에 필요한 개별 트랙 주소는 다운로드 엔진의 메모리에 보관합니다.

## 빌드

JDK 17, Android SDK Platform 35, Build Tools 35.0.0, Go 1.27.5, Python 3.11 이상을 준비합니다. Android Studio에서 이 폴더를 열거나 `ANDROID_HOME`을 설정하고 실행합니다. Windows에서는 `./gradlew`를 `gradlew.bat`으로 바꾸면 됩니다.

```sh
./gradlew :app:assembleDebug
./gradlew :app:assembleRelease
```

`tools/prepare.py`가 Maven Central과 yt-dlp 공식 릴리스에서 빌드 구성 요소를 받고 SHA-256을 검사합니다. Go 엔진은 Android용 ARM64 실행 파일로 빌드합니다. 경로 설정이 필요하면 `PYTHON` 환경 변수에 Python 실행 파일 경로를, `DAMDA_CACHE`에 다운로드 캐시 경로를 지정하세요.

디버그 APK는 `app/build/outputs/apk/debug`에 생성됩니다. 릴리스 결과물은 `app/build/outputs/apk/release/app-release-unsigned.apk`이며 설치하려면 Android Studio 또는 `apksigner`로 서명해야 합니다. 이 저장소에는 서명 비밀 키가 없습니다. 기존 앱을 업데이트할 때는 이전 APK와 같은 키를 사용해야 합니다.

## 테스트

```sh
./gradlew :app:testDebugUnitTest
(cd engine && go test -race ./...)
(cd engine && DAMDA_INTEGRATION=1 go test -v ./app)
npm install --no-save --no-package-lock playwright
npx playwright install chromium
node tests/ui.cjs
```

Go 통합 테스트는 PATH에 yt-dlp, FFmpeg, FFprobe가 있어야 합니다. 로컬 HTTP 서버로 자체 생성한 영상을 전송하고 트랙 선택과 변환, 파일 검증 및 취소를 확인합니다. 화면 테스트는 네이티브 응답을 테스트 데이터로 대체합니다. `CHROMIUM` 환경 변수로 설치된 브라우저를 지정할 수 있고, `CAPTURE_DIR=screenshots`로 화면을 저장할 수 있습니다.

첫 빌드에서는 ARM64용 프로그램을 Android 9 시스템 라이브러리와 QEMU에서 개별 실행해 엔진 초기화, yt-dlp 버전, 오디오·동영상 변환과 결과 코덱을 확인했습니다. 빌드 환경의 네트워크에서 YouTube가 403으로 차단되어 실제 YouTube 다운로드와 실물 휴대폰에서의 전체 동작은 검증하지 못했습니다.

## 구성 요소

- `app/src/main/assets/web`에 화면, 글꼴, 아이콘, 목록 제어 코드가 있습니다.
- `app/src/main/java/kr/damda/android`에서 공유, 파일 선택, 저장, 포그라운드 서비스, 앱 내부 메시지 처리를 담당합니다.
- `engine`에서 트랙 선택, 동시 처리, 다운로드 및 변환, 취소와 검증을 담당합니다.
- 외부 구성 요소의 버전과 소스, 라이선스는 [구성 요소 안내](app/src/main/assets/licenses/Components.txt)와 [글꼴 라이선스](app/src/main/assets/Pretendard-LICENSE.txt)에 있습니다.
