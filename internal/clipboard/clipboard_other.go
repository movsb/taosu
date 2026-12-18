//go:build !darwin && !windows

package clipboard

import "fmt"

func ReadText() (string, error) {
	return "", fmt.Errorf("当前平台暂不支持读取剪贴板")
}
