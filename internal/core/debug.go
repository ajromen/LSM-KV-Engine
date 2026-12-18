package core

import (
	"fmt"
	"io"
	"os"
	"path"

	"github.com/ajromen/LSM-KV-Engine/internal/config"
	"github.com/ajromen/LSM-KV-Engine/internal/sstable"
	"github.com/ajromen/LSM-KV-Engine/pkg/apperr"
)

func (engine *Engine) DataRaw(index int) error {
	basePath := path.Join(config.GetSettings().SavePath, fmt.Sprintf("L0_%06d.sst", index))
	dataPath := basePath + ".data"
	var filePath string
	var readSize int64
	if _, err := os.Stat(dataPath); err == nil {
		filePath = dataPath

		info, err := os.Stat(dataPath)
		if err != nil {
			return apperr.Wrap(apperr.CodeInternal, "engine.DataRaw", err)
		}
		readSize = info.Size()

	} else {
		filePath = basePath

		f, err := os.Open(filePath)
		if err != nil {
			return apperr.Wrap(apperr.CodeNotFound, "engine.DataRaw", err)
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			return apperr.Wrap(apperr.CodeInternal, "engine.DataRaw", err)
		}
		footerBuf := make([]byte, sstable.FooterSize)
		_, err = f.ReadAt(footerBuf, info.Size()-sstable.FooterSize)
		if err != nil {
			return apperr.Wrap(apperr.CodeCorruption, "engine.DataRaw", err)
		}
		footer := &sstable.Footer{}
		footer.Decode(footerBuf)
		readSize = int64(footer.FilterHandler.Offset)
	}
	f, err := os.Open(filePath)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "engine.DataRaw", err)
	}
	defer f.Close()
	buf := make([]byte, readSize)
	n, err := f.ReadAt(buf, 0)
	if err != nil && err != io.EOF {
		return apperr.Wrap(apperr.CodeInternal, "engine.DataRaw", err)
	}
	buf = buf[:n]
	fmt.Println("File:", filePath)
	fmt.Println("Data bytes:", buf)
	fmt.Println("-----")
	return nil
}

func (engine *Engine) WalPrintAll() error {
	return engine.wal.PrintAll()
}
