package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// baseObject is a table or page definition an extension can extend: its number, the names it can
// be named by and its file
type baseObject struct {
	id    int
	names []string
	path  string
}

// objectRef is what an extension's extends_table / extends holds: the object's number, or its name
type objectRef struct {
	id   int
	name string
}

func (r objectRef) String() string {
	if r.name != "" {
		return fmt.Sprintf("%q", r.name)
	}
	return strconv.Itoa(r.id)
}

// parseObjectRef reads the value of extends_table / extends: a whole number, or a name (a text
// that is a whole number counts as the number)
func parseObjectRef(value interface{}) (objectRef, bool) {
	switch v := value.(type) {
	case int:
		return objectRef{id: v}, v > 0
	case string:
		s := strings.TrimSpace(v)
		n, err := strconv.Atoi(s)
		if err == nil {
			return objectRef{id: n}, n > 0
		}
		return objectRef{name: s}, nameKey(s) != ""
	}
	return objectRef{}, false
}

// nameKey compares names without letter case, and with every run of other characters as one
// separator: "Customer Ledger Entry", "Customer_ledger_entry" and "customer ledger entry" match
func nameKey(name string) string {
	var b strings.Builder
	sep := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r > 127 {
			if sep && b.Len() > 0 {
				b.WriteByte('_')
			}
			b.WriteRune(r)
			sep = false
		} else {
			sep = true
		}
	}
	return b.String()
}

// resolveObject finds the object an extension names among objects; kind is "table" or "page"
func resolveObject(kind string, ref objectRef, objects []baseObject) (baseObject, error) {
	var found []baseObject
	key := nameKey(ref.name)
	for _, o := range objects {
		if ref.name == "" {
			if o.id == ref.id {
				found = append(found, o)
			}
			continue
		}
		for _, n := range o.names {
			if nameKey(n) == key {
				found = append(found, o)
				break
			}
		}
	}
	switch len(found) {
	case 0:
		if ref.name == "" {
			return baseObject{}, fmt.Errorf("%s with ID %d not found", kind, ref.id)
		}
		return baseObject{}, fmt.Errorf("%s named %s not found", kind, ref)
	case 1:
		return found[0], nil
	}
	sort.Slice(found, func(i, j int) bool { return found[i].id < found[j].id })
	var list []string
	for _, o := range found {
		list = append(list, fmt.Sprintf("%d %s", o.id, o.names[0]))
	}
	return baseObject{}, fmt.Errorf("%s name %s is used by more than one %s (%s): use the number",
		kind, ref, kind, strings.Join(list, ", "))
}

// definitionFiles lists the object definitions (*.yaml, not *.extend.yaml) below dir
func definitionFiles(dir string) ([]string, error) {
	var files []string
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		name := info.Name()
		if !info.IsDir() && strings.HasSuffix(name, ".yaml") && !strings.HasSuffix(name, ".extend.yaml") {
			files = append(files, path)
		}
		return nil
	})
	return files, err
}

// baseTables reads the tables of the merged definitions: number, name and api_name
func baseTables(outputPath string) ([]baseObject, error) {
	files, err := definitionFiles(filepath.Join(outputPath, "tables"))
	if err != nil {
		return nil, err
	}
	var tables []baseObject
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var def struct {
			Table struct {
				ID      int    `yaml:"id"`
				Name    string `yaml:"name"`
				APIName string `yaml:"api_name"`
			} `yaml:"table"`
		}
		if yaml.Unmarshal(data, &def) != nil || def.Table.ID == 0 {
			continue
		}
		names := []string{def.Table.Name}
		if def.Table.APIName != "" {
			names = append(names, def.Table.APIName)
		}
		tables = append(tables, baseObject{id: def.Table.ID, names: names, path: path})
	}
	return tables, nil
}

// basePages reads the pages of the merged definitions (<id>-<name>.yaml): number and name
func basePages(outputPath string) ([]baseObject, error) {
	pagesPath := filepath.Join(outputPath, "pages")
	entries, err := os.ReadDir(pagesPath)
	if err != nil {
		return nil, err
	}
	var pages []baseObject
	for _, e := range entries {
		file := e.Name()
		if e.IsDir() || !strings.HasSuffix(file, ".yaml") || strings.HasSuffix(file, ".extend.yaml") {
			continue
		}
		var id int
		_, err := fmt.Sscanf(strings.SplitN(file, "-", 2)[0], "%d", &id)
		if err != nil {
			continue
		}
		path := filepath.Join(pagesPath, file)
		var def struct {
			Page struct {
				Name string `yaml:"name"`
			} `yaml:"page"`
		}
		data, err := os.ReadFile(path)
		if err == nil {
			_ = yaml.Unmarshal(data, &def)
		}
		page := baseObject{id: id, path: path, names: []string{strconv.Itoa(id)}}
		if def.Page.Name != "" {
			page.names = []string{def.Page.Name}
		}
		pages = append(pages, page)
	}
	return pages, nil
}
