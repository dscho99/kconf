package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/manifoldco/promptui"
)

// kubectl runs kubectl against the currently selected config (~/.kube/config).
func kubectl(args ...string) ([]byte, error) {
	cmd := exec.Command("kubectl", args...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("kubectl %s: %w", strings.Join(args, " "), err)
	}
	return out, nil
}

type container struct {
	Name  string `json:"name"`
	Image string `json:"image"`
}

type workload struct {
	Kind     string `json:"kind"`
	Metadata struct {
		Name      string `json:"name"`
		Namespace string `json:"namespace"`
	} `json:"metadata"`
	Spec struct {
		Template struct {
			Spec struct {
				Containers []container `json:"containers"`
			} `json:"spec"`
		} `json:"template"`
	} `json:"spec"`
}

func fetchWorkloads(ns string) ([]workload, error) {
	args := []string{"get", "deployments,statefulsets,daemonsets", "-o", "json"}
	if ns == "" {
		args = append(args, "-A")
	} else {
		args = append(args, "-n", ns)
	}
	out, err := kubectl(args...)
	if err != nil {
		return nil, err
	}
	var list struct {
		Items []workload `json:"items"`
	}
	if err := json.Unmarshal(out, &list); err != nil {
		return nil, fmt.Errorf("kubectl 출력 파싱 실패: %w", err)
	}
	return list.Items, nil
}

func cmdImages(ns string) error {
	wls, err := fetchWorkloads(ns)
	if err != nil {
		return err
	}
	if len(wls) == 0 {
		fmt.Println("워크로드가 없습니다")
		return nil
	}
	w := tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
	fmt.Fprintln(w, "NAMESPACE\tKIND\tNAME\tCONTAINER\tIMAGE")
	for _, wl := range wls {
		for _, c := range wl.Spec.Template.Spec.Containers {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n",
				wl.Metadata.Namespace, wl.Kind, wl.Metadata.Name, c.Name, c.Image)
		}
	}
	return w.Flush()
}

type imageTarget struct {
	Namespace string
	Kind      string
	Name      string
	Container string
	Image     string
}

func cmdSetImage(args []string) error {
	if len(args) == 3 {
		out, err := kubectl("set", "image", args[1], args[2], "-n", args[0])
		if err != nil {
			return err
		}
		fmt.Print(string(out))
		return nil
	}
	if len(args) != 0 {
		return fmt.Errorf("usage: kconf setimage [<ns> <kind/name> <container=image>]")
	}
	return setImageInteractive()
}

func setImageInteractive() error {
	wls, err := fetchWorkloads("")
	if err != nil {
		return err
	}
	t, err := pickTarget(imageTargets(wls))
	if err != nil || t == nil {
		return err
	}
	prompt := promptui.Prompt{Label: "새 이미지", Default: t.Image}
	img, err := prompt.Run()
	if err != nil {
		if err == promptui.ErrInterrupt || err == promptui.ErrEOF {
			return nil
		}
		return err
	}
	if img == t.Image {
		fmt.Println("변경 없음")
		return nil
	}
	ref := strings.ToLower(t.Kind) + "/" + t.Name
	out, err := kubectl("set", "image", ref, t.Container+"="+img, "-n", t.Namespace)
	if err != nil {
		return err
	}
	fmt.Print(string(out))
	return nil
}

func imageTargets(wls []workload) []imageTarget {
	ts := make([]imageTarget, 0, len(wls))
	for _, wl := range wls {
		for _, c := range wl.Spec.Template.Spec.Containers {
			ts = append(ts, imageTarget{
				Namespace: wl.Metadata.Namespace,
				Kind:      wl.Kind,
				Name:      wl.Metadata.Name,
				Container: c.Name,
				Image:     c.Image,
			})
		}
	}
	return ts
}

func pickTarget(ts []imageTarget) (*imageTarget, error) {
	if len(ts) == 0 {
		fmt.Println("워크로드가 없습니다")
		return nil, nil
	}
	prompt := promptui.Select{
		Label: "이미지를 교체할 컨테이너 (/ 입력으로 검색)",
		Items: ts,
		Size:  15,
		Templates: &promptui.SelectTemplates{
			Active:   `▸ {{ .Namespace | cyan }}/{{ .Name | cyan }} [{{ .Container }}]  {{ .Image | faint }}`,
			Inactive: `  {{ .Namespace }}/{{ .Name }} [{{ .Container }}]  {{ .Image | faint }}`,
			Selected: `{{ "✔" | green }} {{ .Namespace }}/{{ .Name }} [{{ .Container }}]`,
		},
		Searcher: func(input string, index int) bool {
			t := ts[index]
			s := strings.ToLower(t.Namespace + " " + t.Name + " " + t.Container + " " + t.Image)
			return strings.Contains(s, strings.ToLower(input))
		},
	}
	idx, _, err := prompt.Run()
	if err != nil {
		if err == promptui.ErrInterrupt || err == promptui.ErrEOF {
			return nil, nil
		}
		return nil, err
	}
	return &ts[idx], nil
}

// cmdData shows configmap/secret contents; kind is "configmap" or "secret".
// args: [] | [ns] | [ns name]. Without a name, pick interactively.
func cmdData(kind string, args []string) error {
	ns, name := "", ""
	if len(args) > 0 {
		ns = args[0]
	}
	if len(args) > 1 {
		name = args[1]
	}
	if name == "" {
		picked, err := pickObject(kind, ns)
		if err != nil || picked == "" {
			return err
		}
		parts := strings.SplitN(picked, "/", 2)
		ns, name = parts[0], parts[1]
	}
	return showData(kind, ns, name)
}

func pickObject(kind, ns string) (string, error) {
	jp := `jsonpath={range .items[*]}{.metadata.namespace}/{.metadata.name}{"\n"}{end}`
	args := []string{"get", kind, "-o", jp}
	if ns == "" {
		args = append(args, "-A")
	} else {
		args = append(args, "-n", ns)
	}
	out, err := kubectl(args...)
	if err != nil {
		return "", err
	}
	names := strings.Fields(string(out))
	if len(names) == 0 {
		fmt.Printf("%s 이(가) 없습니다\n", kind)
		return "", nil
	}
	prompt := promptui.Select{
		Label: kind + " 선택 (/ 입력으로 검색)",
		Items: names,
		Size:  15,
		Searcher: func(input string, index int) bool {
			return strings.Contains(strings.ToLower(names[index]), strings.ToLower(input))
		},
	}
	idx, _, err := prompt.Run()
	if err != nil {
		if err == promptui.ErrInterrupt || err == promptui.ErrEOF {
			return "", nil
		}
		return "", err
	}
	return names[idx], nil
}

func showData(kind, ns, name string) error {
	out, err := kubectl("get", kind, name, "-n", ns, "-o", "json")
	if err != nil {
		return err
	}
	var obj struct {
		Data map[string]string `json:"data"`
	}
	if err := json.Unmarshal(out, &obj); err != nil {
		return fmt.Errorf("kubectl 출력 파싱 실패: %w", err)
	}
	if len(obj.Data) == 0 {
		fmt.Println("(data 없음)")
		return nil
	}
	keys := make([]string, 0, len(obj.Data))
	for k := range obj.Data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := obj.Data[k]
		if kind == "secret" {
			if dec, err := base64.StdEncoding.DecodeString(v); err == nil {
				v = string(dec)
			}
		}
		fmt.Printf("─── %s ───\n%s\n", k, strings.TrimRight(v, "\n"))
	}
	return nil
}
