// Package media 提供解析后最终媒体源的边界校验：
// ResolveInputPath 只校验用户提交的路径，目录解析挑选出的实际文件
// （含根内指向根外的符号链接）必须在交给外部工具前再次校验。

package media

import (
	"errors"
	"os"
	"path/filepath"
)

// maxTreeScanEntries 是整树校验的条目上限，防止异常目录树无界扫描。
// 正常 BDMV/DVD 树远小于此；做种整树扫描与 mkbrr 本身同量级。
const maxTreeScanEntries = 1_000_000

// boundaryRootsForInput 根据输入路径来源决定最终源的允许范围：
// 输入位于媒体根内时，最终源必须仍在媒体根内；输入位于系统临时目录时
// （上传文件、ISO 挂载点均为服务端创建），最终源必须仍在临时目录内。
// 两者都不在时拒绝，避免解析器被直接调用时无边界。
func boundaryRootsForInput(input string) ([]string, error) {
	if roots, err := ResolveRoots(MediaRoots()); err == nil {
		if _, err := evaluatedWithinRoots(roots, input); err == nil {
			return roots, nil
		}
	}
	tempRoot := os.TempDir()
	if _, err := evaluatedWithinRoots([]string{tempRoot}, input); err == nil {
		return []string{tempRoot}, nil
	}
	return nil, errors.New("path is outside MEDIA_ROOTS")
}

// validateFinalSource 校验解析出的最终文件/目录在边界内（符号链接解析后），
// 返回解析后的实际路径。
func validateFinalSource(input, final string) (string, error) {
	roots, err := boundaryRootsForInput(input)
	if err != nil {
		return "", err
	}
	return evaluatedWithinRoots(roots, final)
}

// validateFinalSourceWithin 校验最终源位于指定目录内（ISO 挂载点内部路径）。
func validateFinalSourceWithin(root, final string) (string, error) {
	return evaluatedWithinRoots([]string{root}, final)
}

// validateTreeWithinBoundary 校验目录本身及树内所有符号链接目标都在边界内。
// BDInfo/DVD 等外部工具会整树扫描并跟随链接，仅校验根目录不够。
// 校验顺序：先确认目录解析后在边界内，再遍历解析后的目录，避免遍历到根外。
// 目录符号链接指向根内时必须进入目标继续查：目标内可能再有指向根外的链接，
// filepath.WalkDir 默认不跟随目录链接，会漏掉这种嵌套逃逸。
// visited 按解析后真实路径去重，既防循环链接无限递归，也避免重复扫描。
// 断裂或无法解析的链接按越界拒绝，不静默放过。
func validateTreeWithinBoundary(input, dir string) (string, error) {
	roots, err := boundaryRootsForInput(input)
	if err != nil {
		return "", err
	}
	evaluatedDir, err := evaluatedWithinRoots(roots, dir)
	if err != nil {
		return "", err
	}
	visited := map[string]bool{}
	stack := []string{evaluatedDir}
	scanned := 0
	for len(stack) > 0 {
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if visited[current] {
			continue
		}
		visited[current] = true
		entries, err := os.ReadDir(current)
		if err != nil {
			return "", err
		}
		for _, entry := range entries {
			scanned++
			if scanned > maxTreeScanEntries {
				return "", errors.New("directory tree too large to validate")
			}
			path := filepath.Join(current, entry.Name())
			info, err := os.Lstat(path)
			if err != nil {
				return "", err
			}
			if info.Mode()&os.ModeSymlink != 0 {
				evaluated, err := evaluatedWithinRoots(roots, path)
				if err != nil {
					return "", errors.New("path is outside MEDIA_ROOTS")
				}
				target, err := os.Stat(evaluated)
				if err != nil {
					return "", err
				}
				if target.IsDir() && !visited[evaluated] {
					stack = append(stack, evaluated)
				}
				continue
			}
			if info.IsDir() && !visited[path] {
				stack = append(stack, path)
			}
		}
	}
	return evaluatedDir, nil
}

// ValidateResolvedSource 供 media 包外入口（如做种）在把解析后路径交给
// 外部工具前做同样的最终源边界校验。
func ValidateResolvedSource(input, final string) (string, error) {
	return validateFinalSource(input, final)
}

// ValidateSourceTree 校验目录整树（含符号链接目标）都在边界内，
// 供会整树扫描的外部工具入口使用。
func ValidateSourceTree(input, dir string) (string, error) {
	return validateTreeWithinBoundary(input, dir)
}
