package storage

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/NezhaCyber/weep/internal/constants"
)

// 原子落盘：先写同目录临时文件，chmod 后再 rename。
//
// 为什么不用 os.WriteFile：导出/缓存都可能被 CTRL-C 或磁盘写入中断打断，
// 半截 JSON 既读不出来，又会被下一次「命中缓存」误当成有效结果。
// rename 在同一文件系统上是原子的，读者只会看到完整的旧文件或完整的新文件。

// WriteFileAtomic 把数据原子写到 path，权限固定为 0600。
func WriteFileAtomic(path string, data []byte, permission os.FileMode) error {
	if permission == 0 {
		permission = constants.FILE_PERMISSION
	}

	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, constants.DIR_PERMISSION); err != nil {
		return err
	}

	temporary, err := os.CreateTemp(directory, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}

	temporaryPath := temporary.Name()

	// 失败路径统一清理临时文件；成功时 rename 之后 Remove 是 no-op。
	defer func() { _ = os.Remove(temporaryPath) }()

	if err := writeAndSync(temporary, data); err != nil {
		return err
	}

	if err := temporary.Chmod(permission); err != nil {
		_ = temporary.Close()

		return err
	}

	if err := temporary.Close(); err != nil {
		return err
	}

	return os.Rename(temporaryPath, path)
}

// writeAndSync 写入并 flush，确保 rename 前的数据已经落到内核缓冲区。
func writeAndSync(file *os.File, data []byte) error {
	if _, err := file.Write(data); err != nil {
		_ = file.Close()

		return err
	}

	if err := file.Sync(); err != nil {
		_ = file.Close()

		return err
	}

	return nil
}

// ErrNotRegularFile 表示目标路径存在但不是普通文件（目录 / 设备等）。
var ErrNotRegularFile = errors.New("目标路径不是普通文件")

// ValidateOutputPath 校验导出目标：已存在的目录会被拒绝（否则 rename 会失败）。
func ValidateOutputPath(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}

		return err
	}

	if info.IsDir() {
		return ErrNotRegularFile
	}

	return nil
}
