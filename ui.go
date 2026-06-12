package main

import (
	"fmt"
	"strings"

	"github.com/manifoldco/promptui"
)

type item struct {
	Name    string
	Desc    string
	Server  string
	Current bool
}

func cmdInteractive(st *store) error {
	names, err := st.names()
	if err != nil {
		return err
	}
	if len(names) == 0 {
		fmt.Println("등록된 config가 없습니다. kconf import 또는 kconf add로 추가하세요.")
		return nil
	}
	cur := st.current()
	items := make([]item, 0, len(names))
	cursor := 0
	for i, n := range names {
		if n == cur {
			cursor = i
		}
		items = append(items, item{
			Name:    n,
			Desc:    st.desc(n),
			Server:  st.server(n),
			Current: n == cur,
		})
	}

	prompt := promptui.Select{
		Label:     "Switch Kube Config (/ 입력으로 검색)",
		Items:     items,
		CursorPos: cursor,
		Size:      12,
		Templates: &promptui.SelectTemplates{
			Active:   `▸ {{ .Name | cyan }}{{ if .Current }} {{ "*" | green }}{{ end }}  {{ .Desc | faint }}`,
			Inactive: `  {{ .Name }}{{ if .Current }} {{ "*" | green }}{{ end }}  {{ .Desc | faint }}`,
			Selected: `{{ "✔" | green }} {{ .Name | cyan }}  {{ .Desc | faint }}`,
			Details: `
--------- Config ---------
{{ "Name:" | faint }}   {{ .Name }}
{{ "Desc:" | faint }}   {{ .Desc }}
{{ "Server:" | faint }} {{ .Server }}`,
		},
		Searcher: func(input string, index int) bool {
			it := items[index]
			s := strings.ToLower(it.Name + " " + it.Desc)
			return strings.Contains(s, strings.ToLower(input))
		},
		StartInSearchMode: false,
		HideSelected:      false,
	}

	idx, _, err := prompt.Run()
	if err != nil {
		if err == promptui.ErrInterrupt || err == promptui.ErrEOF {
			return nil
		}
		return err
	}
	chosen := items[idx]
	if chosen.Current {
		fmt.Printf("이미 %s 사용 중입니다\n", chosen.Name)
		return nil
	}
	return cmdUse(st, chosen.Name)
}
