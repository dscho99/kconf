package main

import (
	"fmt"
	"os"
	"strings"
)

const usage = `kconf - 설명(description)과 함께 여러 kubeconfig를 관리/전환하는 도구

전환:
  kconf                      인터랙티브 선택 (방향키 이동, / 입력으로 검색)
  kconf <name>               <name>으로 바로 전환  (예: kconf 150)
  kconf use <name>           위와 동일
  kconf current              현재 사용 중인 config 표시

조회:
  kconf ls                   목록 출력 (현재는 * 표시, 설명/서버 주소 포함)
  kconf desc <name>          <name>의 설명 출력

클러스터 (현재 사용 중인 config 대상, kubectl 필요):
  kconf images [ns]          Deployment/StatefulSet/DaemonSet 컨테이너 이미지 목록
  kconf setimage             인터랙티브로 컨테이너를 골라 이미지 교체
  kconf setimage <ns> <kind/name> <container=image>
                             바로 교체 (예: kconf setimage default deployment/api api=nginx:1.27)
  kconf cm [ns] [name]       ConfigMap 내용 확인 (이름 생략 시 목록에서 선택)
  kconf secret [ns] [name]   Secret 내용 확인 (base64 디코딩해서 출력)

관리:
  kconf desc <name> <text>   설명 저장  (예: kconf desc 150 "스테이징 클러스터")
  kconf add <file> <name> [desc...]
                             kubeconfig 파일을 복사해 등록
                             (예: kconf add ./new.yaml prod "운영 클러스터")
  kconf ssh <[user@]host[:path]> <name> [desc...]
                             원격 서버에서 kubeconfig를 ssh로 받아와 등록
                             경로 생략 시 ~/.kube/config
                             (예: kconf ssh root@10.140.0.150 150 "스테이징"
                                  kconf ssh root@host:/etc/kubernetes/admin.conf prod)
  kconf rename <old> <new>   이름 변경 (설명/현재 상태 유지)
  kconf rm <name>            삭제 (확인 후 진행, 사용 중이면 거부)
  kconf import               ~/.kube/*_config 파일들을 일괄 등록 (원본 유지)

자동완성:
  kconf completion zsh       zsh 자동완성 스크립트 출력
                             (~/.zshrc에 추가: source <(kconf completion zsh))

동작 방식:
  config 파일은 ~/.kube/configs/<name>.yaml 에 보관되고,
  설명은 ~/.kube/configs/meta.yaml 에 저장됩니다.
  전환 시 ~/.kube/config 심볼릭 링크를 교체합니다.
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	st, err := openStore()
	if err != nil {
		return err
	}

	if len(args) == 0 {
		return cmdInteractive(st)
	}

	switch args[0] {
	case "ls", "list":
		return cmdList(st)
	case "current":
		return cmdCurrent(st)
	case "use":
		if len(args) < 2 {
			return fmt.Errorf("usage: kconf use <name>")
		}
		return cmdUse(st, args[1])
	case "desc":
		if len(args) < 2 {
			return fmt.Errorf("usage: kconf desc <name> [text]")
		}
		return cmdDesc(st, args[1], strings.Join(args[2:], " "))
	case "add":
		if len(args) < 3 {
			return fmt.Errorf("usage: kconf add <file> <name> [desc...]")
		}
		return cmdAdd(st, args[1], args[2], strings.Join(args[3:], " "))
	case "ssh":
		if len(args) < 3 {
			return fmt.Errorf("usage: kconf ssh <[user@]host[:path]> <name> [desc...]")
		}
		return cmdSSH(st, args[1], args[2], strings.Join(args[3:], " "))
	case "rename":
		if len(args) < 3 {
			return fmt.Errorf("usage: kconf rename <old> <new>")
		}
		return cmdRename(st, args[1], args[2])
	case "rm", "remove", "delete":
		if len(args) < 2 {
			return fmt.Errorf("usage: kconf rm <name>")
		}
		return cmdRemove(st, args[1])
	case "import":
		return cmdImport(st)
	case "images", "img":
		ns := ""
		if len(args) > 1 {
			ns = args[1]
		}
		return cmdImages(ns)
	case "setimage", "si":
		return cmdSetImage(args[1:])
	case "cm", "configmap":
		return cmdData("configmap", args[1:])
	case "secret", "sec":
		return cmdData("secret", args[1:])
	case "completion":
		return cmdCompletion(args[1:])
	case "__names":
		return cmdNames(st)
	case "help", "h", "-h", "--h", "-help", "--help":
		fmt.Print(usage)
		return nil
	default:
		if strings.HasPrefix(args[0], "-") {
			fmt.Print(usage)
			return fmt.Errorf("알 수 없는 옵션: %s", args[0])
		}
		// shortcut: kconf <name> == kconf use <name>
		return cmdUse(st, args[0])
	}
}
