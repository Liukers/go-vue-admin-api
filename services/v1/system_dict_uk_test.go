package v1

import (
	"testing"

	"go-vue-admin/global"
	"go-vue-admin/models"
)

// TestDictDataCompositeUniqueIndex 复合唯一索引兜底：
// 绕过应用层校验直接插重复 (dict_type, dict_value) 应被数据库拒绝
func TestDictDataCompositeUniqueIndex(t *testing.T) {
	setupDictDB(t)
	s := &SystemDictService{}
	createType(t, s, "biz_uk_test")
	createData(t, s, "biz_uk_test", "甲", "a", 1)

	// 直插重复（绕过 checkValueUnique）：唯一索引应报错
	err := global.DB.Create(&models.SystemDictData{
		DictType: "biz_uk_test", DictLabel: "甲2", DictValue: "a",
	}).Error
	if err == nil {
		t.Error("重复 (dict_type, dict_value) 应被唯一索引拒绝")
	}
}
