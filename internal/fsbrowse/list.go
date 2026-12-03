package fsbrowse

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

const maxEntries = 500

// DirEntry is one child directory under ListResult.Path.
type DirEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
 File bool `json:"file,omitempty"`
}

// ListResult is the response for listing directories at Path.
type ListResult struct {
	Path    string     `json:"path"`
	Parent  string     `json:"parent"`
	Entries []DirEntry `json:"entries"`
}

// ListDirectories returns immediate child directories of dir. Empty dir uses the platform root.
func ListDirectories(dir string) (ListResult, error) {return listEntries(dir,false)}
func ListPEMFiles(dir string)(ListResult,error){return listEntries(dir,true)}
func listEntries(dir string,files bool)(ListResult,error){
	dir = strings.TrimSpace(dir)
	if dir == "" {
		dir = defaultRoot()
	}
	dir = filepath.Clean(dir)
	if !filepath.IsAbs(dir) {
		return ListResult{}, fmt.Errorf("路径必须为绝对路径")
	}
	info, err := os.Stat(dir)
	if err != nil {
		return ListResult{}, fmt.Errorf("无法访问目录：%s", dir)
	}
	if !info.IsDir() {
		return ListResult{}, fmt.Errorf("不是目录：%s", dir)
	}

	entries, err := readEntries(dir,files)
	if err != nil {
		return ListResult{}, err
	}
	parent := parentDir(dir)
	return ListResult{
		Path:    dir,
		Parent:  parent,
		Entries: entries,
	}, nil
}

func readSubdirs(dir string) ([]DirEntry,error){return readEntries(dir,false)}
func readEntries(dir string,files bool)([]DirEntry,error){
	items, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("读取目录失败：%s", err.Error())
	}
	out := make([]DirEntry, 0, len(items))
	for _, item := range items {
		isFile:=false
  if !item.IsDir(){
   if !files{continue}
   ext:=strings.ToLower(filepath.Ext(item.Name()))
   if ext!=".pem"&&ext!=".crt"&&ext!=".cer"&&ext!=".key"{continue}
   info,err:=os.Stat(filepath.Join(dir,item.Name()));if err!=nil||!info.Mode().IsRegular()||info.Size()>1<<20{continue}
   isFile=true
  }
		name := item.Name()
		if name == "" || name == "." || name == ".." {
			continue
		}
		out = append(out, DirEntry{
			Name: name,
			Path: filepath.Join(dir, name),File:isFile,
		})
		if len(out) >= maxEntries {
			break
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func defaultRoot() string {
	if runtime.GOOS == "windows" {
		return "C:\\"
	}
	return "/"
}

func parentDir(dir string) string {
	dir = filepath.Clean(dir)
	root := defaultRoot()
	if dir == root {
		return ""
	}
	if runtime.GOOS != "windows" && dir == "/" {
		return ""
	}
	parent := filepath.Dir(dir)
	if parent == dir {
		return ""
	}
	return parent
}
