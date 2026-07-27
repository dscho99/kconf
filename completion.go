package main

import (
	"fmt"
	"strings"
)

// zshCompletion completes subcommands, config names (with descriptions),
// namespaces, and cm/secret names. Candidates come from `kconf __names`
// and kubectl at completion time.
const zshCompletion = `#compdef kconf

_kconf() {
  local -a subcmds names
  subcmds=(
    'use:config 전환'
    'current:현재 config 표시'
    'ls:목록 출력'
    'desc:설명 보기/저장'
    'add:kubeconfig 파일 등록'
    'ssh:원격에서 받아와 등록'
    'rename:이름 변경'
    'rm:삭제'
    'import:~/.kube/*_config 일괄 등록'
    'images:컨테이너 이미지 목록'
    'setimage:이미지 교체'
    'cm:ConfigMap 내용 확인'
    'secret:Secret 내용 확인'
    'completion:자동완성 스크립트 출력'
    'help:도움말'
  )
  if (( CURRENT == 2 )); then
    names=(${(f)"$(kconf __names 2>/dev/null)"})
    _describe -t configs 'config' names
    _describe -t commands 'command' subcmds
    return
  fi
  case $words[2] in
    use|desc|rename|rm)
      names=(${(f)"$(kconf __names 2>/dev/null)"})
      _describe -t configs 'config' names
      ;;
    images|setimage|cm|secret)
      if (( CURRENT == 3 )); then
        local -a ns
        ns=(${(f)"$(kubectl get namespaces -o jsonpath='{range .items[*]}{.metadata.name}{\"\n\"}{end}' 2>/dev/null)"})
        _describe -t namespaces 'namespace' ns
      elif (( CURRENT == 4 )) && [[ $words[2] == (cm|secret) ]]; then
        local kind=configmaps
        [[ $words[2] == secret ]] && kind=secrets
        local -a objs
        objs=(${(f)"$(kubectl get $kind -n $words[3] -o jsonpath='{range .items[*]}{.metadata.name}{\"\n\"}{end}' 2>/dev/null)"})
        _describe -t objects $words[2] objs
      fi
      ;;
    add)
      (( CURRENT == 3 )) && _files
      ;;
    completion)
      compadd zsh
      ;;
  esac
}

if [ "$funcstack[1]" = "_kconf" ]; then
  _kconf "$@"
else
  if (( ! $+functions[compdef] )); then
    autoload -Uz compinit
    compinit -u
  fi
  compdef _kconf kconf
fi
`

func cmdCompletion(args []string) error {
	if len(args) != 1 || args[0] != "zsh" {
		return fmt.Errorf("usage: kconf completion zsh")
	}
	fmt.Print(zshCompletion)
	return nil
}

// cmdNames prints "name:desc" lines for shell completion (_describe format).
func cmdNames(st *store) error {
	names, err := st.names()
	if err != nil {
		return err
	}
	for _, n := range names {
		d := strings.ReplaceAll(st.desc(n), ":", " ")
		if d == "" {
			fmt.Println(n)
			continue
		}
		fmt.Printf("%s:%s\n", n, d)
	}
	return nil
}
