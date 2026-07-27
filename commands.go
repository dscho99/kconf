package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"text/tabwriter"

	"github.com/manifoldco/promptui"
	"gopkg.in/yaml.v3"
)

func cmdList(st *store) error {
	names, err := st.names()
	if err != nil {
		return err
	}
	if len(names) == 0 {
		fmt.Println("등록된 config가 없습니다. kconf import 또는 kconf add로 추가하세요.")
		return nil
	}
	cur := st.current()
	w := tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
	fmt.Fprintln(w, "  \tNAME\tDESCRIPTION\tSERVER")
	for _, n := range names {
		mark := " "
		if n == cur {
			mark = "*"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", mark, n, st.desc(n), st.server(n))
	}
	return w.Flush()
}

func cmdCurrent(st *store) error {
	cur := st.current()
	if cur == "" {
		fmt.Println("(kconf로 관리되지 않는 상태입니다 — ~/.kube/config가 심볼릭 링크가 아님)")
		return nil
	}
	fmt.Printf("%s  %s\n", cur, st.desc(cur))
	return nil
}

func cmdUse(st *store, name string) error {
	if err := st.switchTo(name); err != nil {
		return err
	}
	fmt.Printf("✔ %s 로 전환했습니다  %s\n", name, st.desc(name))
	return nil
}

func cmdDesc(st *store, name, text string) error {
	if !st.exists(name) {
		return fmt.Errorf("config %q not found", name)
	}
	if text == "" {
		fmt.Println(st.desc(name))
		return nil
	}
	st.meta.Descriptions[name] = text
	return st.saveMeta()
}

func cmdAdd(st *store, file, name, desc string) error {
	if st.exists(name) {
		return fmt.Errorf("config %q already exists", name)
	}
	if err := copyFile(file, st.path(name)); err != nil {
		return err
	}
	if desc != "" {
		st.meta.Descriptions[name] = desc
		if err := st.saveMeta(); err != nil {
			return err
		}
	}
	fmt.Printf("✔ %s 등록 완료\n", name)
	return nil
}

func cmdRename(st *store, old, new_ string) error {
	if !st.exists(old) {
		return fmt.Errorf("config %q not found", old)
	}
	if st.exists(new_) {
		return fmt.Errorf("config %q already exists", new_)
	}
	wasCurrent := st.current() == old
	if err := os.Rename(st.path(old), st.path(new_)); err != nil {
		return err
	}
	if d, ok := st.meta.Descriptions[old]; ok {
		st.meta.Descriptions[new_] = d
		delete(st.meta.Descriptions, old)
		if err := st.saveMeta(); err != nil {
			return err
		}
	}
	if wasCurrent {
		return st.switchTo(new_)
	}
	return nil
}

func cmdRemove(st *store, name string) error {
	if !st.exists(name) {
		return fmt.Errorf("config %q not found", name)
	}
	if st.current() == name {
		return fmt.Errorf("현재 사용 중인 config는 삭제할 수 없습니다. 먼저 다른 config로 전환하세요.")
	}
	confirm := promptui.Prompt{Label: fmt.Sprintf("%s 삭제", name), IsConfirm: true}
	if _, err := confirm.Run(); err != nil {
		fmt.Println("취소했습니다")
		return nil
	}
	if err := os.Remove(st.path(name)); err != nil {
		return err
	}
	delete(st.meta.Descriptions, name)
	return st.saveMeta()
}

// cmdSSH fetches a kubeconfig from a remote host over ssh and registers it.
// remote is [user@]host[:path]; path defaults to ~/.kube/config.
func cmdSSH(st *store, remote, name, desc string) error {
	if st.exists(name) {
		return fmt.Errorf("config %q already exists", name)
	}
	host, path := splitRemote(remote)
	fmt.Printf("%s 에서 %s 가져오는 중...\n", host, path)
	cmd := exec.Command("ssh", host, "cat "+path)
	cmd.Stdin = os.Stdin
	cmd.Stderr = os.Stderr // 패스워드/호스트 키 프롬프트, 경고가 터미널에 바로 보이도록
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("ssh 실패: %w", err)
	}
	var kc struct {
		Clusters []any `yaml:"clusters"`
	}
	if yaml.Unmarshal(out, &kc) != nil || len(kc.Clusters) == 0 {
		return fmt.Errorf("%s:%s 는 kubeconfig 형식이 아닙니다", host, path)
	}
	hostAddr := host
	if i := strings.Index(hostAddr, "@"); i >= 0 {
		hostAddr = hostAddr[i+1:]
	}
	var replaced []string
	out, replaced = rewriteServerHost(out, hostAddr)
	for _, old := range replaced {
		fmt.Printf("서버 주소 %s 를 %s 로 치환했습니다\n", old, hostAddr)
	}
	if err := os.WriteFile(st.path(name), out, 0o600); err != nil {
		return err
	}
	if desc != "" {
		st.meta.Descriptions[name] = desc
		if err := st.saveMeta(); err != nil {
			return err
		}
	}
	fmt.Printf("✔ %s 등록 완료\n", name)
	return nil
}

// serverHostRe matches the host part of a cluster server URL in a kubeconfig.
var serverHostRe = regexp.MustCompile(`(?m)^(\s*server:\s*https?://)([^:/\s]+)`)

// rewriteServerHost points every cluster server URL at addr, keeping scheme and
// port. Node-local configs reference 127.0.0.1 or an internal L4 domain that is
// unreachable from outside.
func rewriteServerHost(cfg []byte, addr string) ([]byte, []string) {
	var replaced []string
	out := serverHostRe.ReplaceAllFunc(cfg, func(m []byte) []byte {
		sub := serverHostRe.FindSubmatch(m)
		old := string(sub[2])
		if old == addr {
			return m
		}
		replaced = append(replaced, old)
		return append(append([]byte{}, sub[1]...), addr...)
	})
	return out, replaced
}

func splitRemote(remote string) (host, path string) {
	if i := strings.Index(remote, ":"); i >= 0 {
		return remote[:i], remote[i+1:]
	}
	return remote, "~/.kube/config"
}

// cmdImport copies legacy ~/.kube/*_config files into the store, keeping the
// originals untouched.
func cmdImport(st *store) error {
	matches, err := filepath.Glob(filepath.Join(st.kubeDir, "*_config"))
	if err != nil {
		return err
	}
	imported := 0
	for _, m := range matches {
		name := strings.TrimSuffix(filepath.Base(m), "_config")
		if st.exists(name) {
			fmt.Printf("- %s: 이미 존재, 건너뜀\n", name)
			continue
		}
		if err := copyFile(m, st.path(name)); err != nil {
			return fmt.Errorf("import %s: %w", m, err)
		}
		fmt.Printf("+ %s  (from %s)\n", name, filepath.Base(m))
		imported++
	}
	if imported == 0 && len(matches) == 0 {
		fmt.Println("~/.kube/*_config 패턴에 맞는 파일이 없습니다")
		return nil
	}
	fmt.Printf("✔ %d개 가져옴. 설명은 kconf desc <name> \"...\" 로 추가하세요.\n", imported)
	return nil
}
