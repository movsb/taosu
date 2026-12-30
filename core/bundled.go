package core

import (
	"fmt"
	"io/fs"
)

// LoadBundledDictionary loads the built-in offline vocabulary without user files,
// background services or external dictionary processes.
func LoadBundledDictionary(files fs.FS) (*Dictionary, error) {
	w, p, err := loadInternalRowsFS(files)
	if err != nil {
		return nil, err
	}
	if len(w) == 0 || len(p) == 0 {
		return nil, fmt.Errorf("内置五笔或拼音词库为空")
	}
	d := newDictionary(w, p)
	metadata, err := files.Open("metadata/hanzi.tsv")
	if err != nil {
		return nil, err
	}
	defer metadata.Close()
	d.standardLevels, err = readStandardLevels(metadata)
	return d, err
}
