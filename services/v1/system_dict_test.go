package v1

import (
	"errors"
	"testing"

	"go-vue-admin/global"
	"go-vue-admin/models"
	"go-vue-admin/models/res"
)

// setupDictDB 准备字典表并重置包级缓存（缓存是用例间共享状态，必须隔离）
func setupDictDB(t *testing.T) {
	t.Helper()
	setupUserDB(t) // 复用 sqlite 初始化（global.DB/Log）
	if err := global.DB.AutoMigrate(&models.SystemDictType{}, &models.SystemDictData{}); err != nil {
		t.Fatalf("AutoMigrate失败: %v", err)
	}
	invalidateDictCache()
	t.Cleanup(invalidateDictCache)
}

func createType(t *testing.T, s *SystemDictService, dictType string) {
	t.Helper()
	if err := s.CreateDictType(&models.SystemDictTypeReq{DictName: "测试-" + dictType, DictType: dictType}); err != nil {
		t.Fatalf("创建类型 %s 失败: %v", dictType, err)
	}
}

func createData(t *testing.T, s *SystemDictService, dictType, label, value string, sort int) {
	t.Helper()
	if err := s.CreateDictData(&models.SystemDictDataReq{
		DictType: dictType, DictLabel: label, DictValue: value, DictSort: sort,
	}); err != nil {
		t.Fatalf("创建数据项 %s/%s 失败: %v", dictType, value, err)
	}
}

func mustTypeID(t *testing.T, dictType string) uint {
	t.Helper()
	var dt models.SystemDictType
	if err := global.DB.Where("dict_type = ?", dictType).First(&dt).Error; err != nil {
		t.Fatalf("查询类型 %s 失败: %v", dictType, err)
	}
	return dt.ID
}

func mustDataID(t *testing.T, dictType, value string) uint {
	t.Helper()
	var d models.SystemDictData
	if err := global.DB.Where("dict_type = ? AND dict_value = ?", dictType, value).First(&d).Error; err != nil {
		t.Fatalf("查询数据项 %s/%s 失败: %v", dictType, value, err)
	}
	return d.ID
}

func TestDictTypeCRUD(t *testing.T) {
	setupDictDB(t)
	s := &SystemDictService{}

	createType(t, s, "biz_order_status")

	// 列表 + keyword
	types, total, err := s.ListDictTypes(1, 10, "order")
	if err != nil || total != 1 || types[0].DictType != "biz_order_status" {
		t.Errorf("列表 = %v(total=%d, err=%v)", types, total, err)
	}

	// 编码唯一冲突
	assertAppErrCode(t, s.CreateDictType(&models.SystemDictTypeReq{DictName: "x", DictType: "biz_order_status"}), res.ErrorCodeBusinessError)

	// 编码格式校验
	for _, bad := range []string{"Sys_Status", "1sys", "sys-status", "sys status", "sys.status"} {
		if err := s.CreateDictType(&models.SystemDictTypeReq{DictName: "x", DictType: bad}); err == nil {
			t.Errorf("非法编码 %q 应被拒", bad)
		}
	}

	// 非内置类型允许改编码，数据项级联更新
	createData(t, s, "biz_order_status", "待支付", "0", 1)
	id := mustTypeID(t, "biz_order_status")
	if err := s.UpdateDictType(id, &models.SystemDictTypeReq{DictName: "订单状态", DictType: "biz_order_state"}); err != nil {
		t.Fatalf("改编码失败: %v", err)
	}
	var dataCount int64
	global.DB.Model(&models.SystemDictData{}).Where("dict_type = ?", "biz_order_state").Count(&dataCount)
	if dataCount != 1 {
		t.Errorf("改编码后数据项级联更新: dict_type=biz_order_state 的项 = %d, 期望 1", dataCount)
	}

	// 删除（级联删数据项）
	if err := s.DeleteDictType(id); err != nil {
		t.Fatalf("删除类型失败: %v", err)
	}
	global.DB.Model(&models.SystemDictData{}).Where("dict_type = ?", "biz_order_state").Count(&dataCount)
	if dataCount != 0 {
		t.Errorf("删除类型后数据项应级联删除, 剩余 %d", dataCount)
	}
}

func TestDictDataCRUDAndUnique(t *testing.T) {
	setupDictDB(t)
	s := &SystemDictService{}

	createType(t, s, "biz_color")
	createData(t, s, "biz_color", "红", "red", 1)

	// 同类型内 value 唯一
	assertAppErrCode(t, s.CreateDictData(&models.SystemDictDataReq{
		DictType: "biz_color", DictLabel: "红色2", DictValue: "red",
	}), res.ErrorCodeBusinessError)

	// 类型不存在
	assertAppErrCode(t, s.CreateDictData(&models.SystemDictDataReq{
		DictType: "biz_not_exist", DictLabel: "x", DictValue: "x",
	}), res.ErrorCodeBusinessError)

	// 编辑（非内置可改 value，冲突被拒）
	createData(t, s, "biz_color", "蓝", "blue", 2)
	blueID := mustDataID(t, "biz_color", "blue")
	if err := s.UpdateDictData(blueID, &models.SystemDictDataReq{
		DictType: "biz_color", DictLabel: "蓝", DictValue: "red", DictSort: 2,
	}); err == nil {
		t.Error("改成已存在 value 应被拒")
	}
	if err := s.UpdateDictData(blueID, &models.SystemDictDataReq{
		DictType: "biz_color", DictLabel: "深蓝", DictValue: "navy", DictSort: 3, TagType: "primary",
	}); err != nil {
		t.Fatalf("编辑失败: %v", err)
	}

	// 删除
	if err := s.DeleteDictData(blueID); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
}

func TestBuiltinDictProtection(t *testing.T) {
	setupDictDB(t)
	s := &SystemDictService{}

	if err := EnsureBuiltinDicts(global.DB); err != nil {
		t.Fatalf("种子失败: %v", err)
	}

	// 内置类型：删除被拒、改编码被拒
	typeID := mustTypeID(t, "sys_user_status")
	assertAppErrCode(t, s.DeleteDictType(typeID), res.ErrorCodeBusinessError)
	assertAppErrCode(t, s.UpdateDictType(typeID, &models.SystemDictTypeReq{
		DictName: "用户状态", DictType: "sys_user_state",
	}), res.ErrorCodeBusinessError)

	// 内置数据项：删除被拒、改 value 被拒；label/tag/sort 可改
	dataID := mustDataID(t, "sys_user_status", "1")
	assertAppErrCode(t, s.DeleteDictData(dataID), res.ErrorCodeBusinessError)
	assertAppErrCode(t, s.UpdateDictData(dataID, &models.SystemDictDataReq{
		DictType: "sys_user_status", DictLabel: "启用", DictValue: "9",
	}), res.ErrorCodeBusinessError)
	if err := s.UpdateDictData(dataID, &models.SystemDictDataReq{
		DictType: "sys_user_status", DictLabel: "正常", DictValue: "1", DictSort: 5, TagType: "warning",
	}); err != nil {
		t.Fatalf("内置项改 label/tag/sort 应允许: %v", err)
	}
	items := s.GetDictItems("sys_user_status")
	found := false
	for _, it := range items {
		if it.DictValue == "1" && it.DictLabel == "正常" && it.TagType == "warning" && it.DictSort == 5 {
			found = true
		}
	}
	if !found {
		t.Errorf("内置项 label/tag/sort 修改未生效: %v", items)
	}
}

func TestDictRuntimeQuery(t *testing.T) {
	setupDictDB(t)
	s := &SystemDictService{}

	if err := EnsureBuiltinDicts(global.DB); err != nil {
		t.Fatalf("种子失败: %v", err)
	}

	// 内置字典按 sort 排序返回启用项
	items := s.GetDictItems("sys_menu_type")
	if len(items) != 3 || items[0].DictValue != "1" || items[2].DictValue != "3" {
		t.Errorf("sys_menu_type = %v, 期望 3 项按 sort 排序", items)
	}

	// 禁用数据项不出现
	dataID := mustDataID(t, "sys_menu_type", "3")
	if err := s.UpdateDictData(dataID, &models.SystemDictDataReq{
		DictType: "sys_menu_type", DictLabel: "按钮", DictValue: "3", DictSort: 3, Status: 2,
	}); err != nil {
		t.Fatalf("禁用数据项失败: %v", err)
	}
	if got := len(s.GetDictItems("sys_menu_type")); got != 2 {
		t.Errorf("禁用一项后 = %d 项, 期望 2", got)
	}

	// 禁用类型返回空
	typeID := mustTypeID(t, "sys_menu_visible")
	if err := s.UpdateDictType(typeID, &models.SystemDictTypeReq{DictName: "菜单可见性", Status: 2}); err != nil {
		t.Fatalf("禁用类型失败: %v", err)
	}
	if got := s.GetDictItems("sys_menu_visible"); len(got) != 0 {
		t.Errorf("禁用类型应返回空, 实际 %v", got)
	}

	// 类型不存在返回空（不报错）
	if got := s.GetDictItems("sys_not_exist"); len(got) != 0 {
		t.Errorf("不存在类型应返回空, 实际 %v", got)
	}
}

func TestDictCacheInvalidation(t *testing.T) {
	setupDictDB(t)
	db := global.DB
	s := &SystemDictService{}

	createType(t, s, "biz_cache")
	createData(t, s, "biz_cache", "甲", "a", 1)
	if got := len(s.GetDictItems("biz_cache")); got != 1 {
		t.Fatalf("初始 = %d 项", got)
	}

	// 直接改库（绕过 service）：缓存仍是旧值
	db.Model(&models.SystemDictData{}).Where("dict_type = ?", "biz_cache").Update("dict_label", "乙")
	if items := s.GetDictItems("biz_cache"); items[0].DictLabel != "甲" {
		t.Errorf("缓存未生效: label = %q, 期望 甲", items[0].DictLabel)
	}

	// 走 service 写：缓存失效读到新值
	dataID := mustDataID(t, "biz_cache", "a")
	if err := s.UpdateDictData(dataID, &models.SystemDictDataReq{
		DictType: "biz_cache", DictLabel: "丙", DictValue: "a", DictSort: 1,
	}); err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	if items := s.GetDictItems("biz_cache"); items[0].DictLabel != "丙" {
		t.Errorf("写后读取 label = %q, 期望 丙（缓存已失效）", items[0].DictLabel)
	}
}

func TestEnsureBuiltinDictsIdempotent(t *testing.T) {
	setupDictDB(t)
	db := global.DB
	s := &SystemDictService{}

	if err := EnsureBuiltinDicts(db); err != nil {
		t.Fatalf("第一次种子失败: %v", err)
	}
	// 用户改过内置项 label
	dataID := mustDataID(t, "sys_user_status", "1")
	if err := s.UpdateDictData(dataID, &models.SystemDictDataReq{
		DictType: "sys_user_status", DictLabel: "已自定义", DictValue: "1", DictSort: 1,
	}); err != nil {
		t.Fatalf("自定义 label 失败: %v", err)
	}

	// 重复执行：不重复、不覆盖用户改动
	if err := EnsureBuiltinDicts(db); err != nil {
		t.Fatalf("重复种子失败: %v", err)
	}
	var typeCount, dataCount int64
	db.Model(&models.SystemDictType{}).Count(&typeCount)
	db.Model(&models.SystemDictData{}).Count(&dataCount)
	wantItems := 0
	for _, seed := range builtinDictSeeds {
		wantItems += len(seed.Items)
	}
	if typeCount != int64(len(builtinDictSeeds)) || dataCount != int64(wantItems) {
		t.Errorf("重复执行后 类型=%d(期望%d) 数据=%d(期望%d)", typeCount, len(builtinDictSeeds), dataCount, wantItems)
	}
	var data models.SystemDictData
	db.First(&data, dataID)
	if data.DictLabel != "已自定义" {
		t.Errorf("种子覆盖了用户改过的 label: %q", data.DictLabel)
	}
}

func TestDictTypeNotExistSentinel(t *testing.T) {
	setupDictDB(t)
	s := &SystemDictService{}
	// 编辑/删除不存在类型 → 404 业务错误
	assertAppErrCode(t, s.UpdateDictType(999999, &models.SystemDictTypeReq{DictName: "x"}), res.ErrorCodeNotFound)
	assertAppErrCode(t, s.DeleteDictType(999999), res.ErrorCodeNotFound)
	var appErr *res.AppError
	if !errors.As(s.DeleteDictData(999999), &appErr) {
		t.Error("删除不存在数据项应返回 AppError")
	}
}

func TestMenuStatusDictSeed(t *testing.T) {
	setupDictDB(t)
	if err := EnsureBuiltinDicts(global.DB); err != nil {
		t.Fatalf("种子失败: %v", err)
	}
	// sys_menu_status（菜单状态）与 sys_menu_visible（可见性）是两个不同字典
	s := &SystemDictService{}
	items := s.GetDictItems("sys_menu_status")
	if len(items) != 2 || items[0].DictLabel != "启用" || items[1].DictLabel != "禁用" {
		t.Errorf("sys_menu_status = %v, 期望 启用/禁用", items)
	}
	var dt models.SystemDictType
	global.DB.Where("dict_type = ?", "sys_menu_status").First(&dt)
	if !dt.BuiltIn {
		t.Error("sys_menu_status 应为内置字典")
	}
}
