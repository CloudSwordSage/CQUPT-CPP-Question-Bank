package submissions

import (
	"os"
)

// Clear 删除提交索引文件并清空内存索引。
// 修改服务器地址或清除全部本地数据时调用。
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byQID = make(map[int][]Submission)
	s.fullySynced = false
	if err := os.Remove(s.path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
