# kconf

설명(description)과 함께 여러 kubeconfig를 관리하고 전환하는 CLI 도구.

여러 클러스터의 config 파일을 `~/.kube/configs/`에 보관하고, 각 config에 한 줄 설명을 붙여
kubecm 스타일 인터랙티브 UI로 전환합니다. 전환은 `~/.kube/config` 심볼릭 링크 교체 방식이라
터미널 전체에 일관되게 적용됩니다.

## 설치

```bash
go build -o kconf .
ln -s "$(pwd)/kconf" /opt/homebrew/bin/kconf
```

## 사용법

```bash
kconf                      # 인터랙티브 선택 (방향키 이동, / 입력으로 검색)
kconf 150                  # 바로 전환
kconf current              # 현재 사용 중인 config 표시
kconf ls                   # 목록 (현재는 * 표시, 설명/서버 주소 포함)

kconf desc 150 "스테이징 클러스터"    # 한 줄 설명 저장
kconf add ./new.yaml prod "운영"     # 파일을 복사해 등록
kconf ssh root@10.0.0.150 150 "스테이징"               # 원격에서 ssh로 받아와 등록
kconf ssh root@host:/etc/kubernetes/admin.conf prod    # 원격 경로 직접 지정
kconf rename old new       # 이름 변경
kconf rm old               # 삭제 (사용 중이면 거부)
kconf import               # 기존 ~/.kube/*_config 파일 일괄 등록
```

### 클러스터 조회/조작 (현재 사용 중인 config 대상, kubectl 필요)

```bash
kconf images               # 전체 워크로드(Deploy/STS/DS) 컨테이너 이미지 목록
kconf images kube-system   # 특정 네임스페이스만
kconf setimage             # 인터랙티브로 컨테이너 골라 이미지 교체 (/ 검색)
kconf setimage default deployment/api api=nginx:1.27   # 바로 교체
kconf cm                   # ConfigMap 목록에서 골라 내용 확인
kconf cm kube-system coredns          # 바로 확인
kconf secret kube-system my-secret    # Secret 내용 확인 (base64 디코딩)
```

## 자동완성 (zsh)

```bash
echo 'source <(kconf completion zsh)' >> ~/.zshrc
```

서브커맨드, config 이름(설명 포함), 네임스페이스, ConfigMap/Secret 이름까지 탭으로 완성됩니다.

## 동작 방식

- config 파일: `~/.kube/configs/<name>.yaml`
- 설명: `~/.kube/configs/meta.yaml`
- 전환 시 `~/.kube/config` 심볼릭 링크를 교체. 기존 일반 파일은 자동 백업 후 교체
- `kconf ssh`: 받아온 config의 서버 주소(`127.0.0.1`, `localhost`, L4 도메인 등 무엇이든)를 SSH 호스트 주소로 자동 치환
