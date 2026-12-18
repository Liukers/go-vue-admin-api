package v1

import (
	"fmt"
	"regexp"
	"sync"
	"sync/atomic"
	"time"

	"go-vue-admin/global"
	"go-vue-admin/models"
	"go-vue-admin/models/constants"
	"go-vue-admin/models/res"

	"gorm.io/gorm"
)

// SystemDictService 数据字典服务
type SystemDictService struct{}

// 运行时字典缓存：map[dictType][]启用数据项（仅启用类型）。
// 与参数配置缓存同款 epoch 失效模式（M1 修复）：查库在锁外，
// 装缓存前比对代际，防止查库期间的旧快照覆盖失效语义
var (
	dictCache      map[string][]models.DictDataItem
	dictCacheMu    sync.RWMutex
	dictCacheEpoch atomic.Int64
)

// dictTypePattern 类型编码格式：小写字母开头，小写字母/数字/下划线（如 sys_user_status）
var dictTypePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// loadDictCache 全量加载启用类型及其启用数据项
func loadDictCache() {
	if global.DB == nil {
		return
	}
	epoch := dictCacheEpoch.Load()

	var types []models.SystemDictType
	if err := global.DB.Where("status = ?", constants.StatusEnabled).Find(&types).Error; err != nil {
		global.Log.Errorf("加载字典类型失败: %v", err)
		return
	}
	var data []models.SystemDictData
	if err := global.DB.Where("status = ?", constants.StatusEnabled).
		Order("dict_sort ASC, id ASC").Find(&data).Error; err != nil {
		global.Log.Errorf("加载字典数据失败: %v", err)
		return
	}

	m := make(map[string][]models.DictDataItem, len(types))
	for _, t := range types {
		m[t.DictType] = make([]models.DictDataItem, 0)
	}
	for _, d := range data {
		if _, ok := m[d.DictType]; !ok {
			continue // 类型被禁用/删除的数据项不进入运行时缓存
		}
		m[d.DictType] = append(m[d.DictType], models.DictDataItem{
			DictLabel: d.DictLabel,
			DictValue: d.DictValue,
			TagType:   d.TagType,
			DictSort:  d.DictSort,
		})
	}

	dictCacheMu.Lock()
	if dictCacheEpoch.Load() == epoch {
		dictCache = m
	}
	dictCacheMu.Unlock()
}

// invalidateDictCache 使字典缓存失效
func invalidateDictCache() {
	dictCacheEpoch.Add(1)
	dictCacheMu.Lock()
	dictCache = nil
	dictCacheMu.Unlock()
}

// GetDictItems 运行时查询：某类型的启用数据项（按 sort 排序）；
// 类型不存在/被禁用均返回空切片（展示枚举场景空即"无选项"，不报错）
func (s *SystemDictService) GetDictItems(dictType string) []models.DictDataItem {
	dictCacheMu.RLock()
	cache := dictCache
	dictCacheMu.RUnlock()
	if cache == nil {
		loadDictCache()
		dictCacheMu.RLock()
		cache = dictCache
		dictCacheMu.RUnlock()
	}
	if items, ok := cache[dictType]; ok {
		// 返回副本，防止调用方修改缓存内容
		out := make([]models.DictDataItem, len(items))
		copy(out, items)
		return out
	}
	return []models.DictDataItem{}
}

// ==================== 类型管理 ====================

// ListDictTypes 分页查询字典类型（keyword 模糊匹配名称/编码）
func (s *SystemDictService) ListDictTypes(page, pageSize int, keyword string) ([]models.SystemDictType, int64, error) {
	var types []models.SystemDictType
	var total int64

	query := global.DB.Model(&models.SystemDictType{})
	if keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("dict_name LIKE ? OR dict_type LIKE ?", like, like)
	}
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	if err := query.Order("id ASC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&types).Error; err != nil {
		return nil, 0, res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	return types, total, nil
}

// CreateDictType 新增字典类型（编码格式校验、唯一冲突业务错误；接口创建的一律非内置）
func (s *SystemDictService) CreateDictType(req *models.SystemDictTypeReq) error {
	if !dictTypePattern.MatchString(req.DictType) {
		return res.NewAppError(res.ErrorCodeParamInvalid, "类型编码必须以小写字母开头，只能含小写字母、数字、下划线")
	}
	var count int64
	global.DB.Model(&models.SystemDictType{}).Where("dict_type = ?", req.DictType).Count(&count)
	if count > 0 {
		return res.NewAppError(res.ErrorCodeBusinessError, "类型编码已存在")
	}

	now := models.LocalTime(time.Now())
	dictType := models.SystemDictType{
		DictName:  req.DictName,
		DictType:  req.DictType,
		Status:    normalizeStatus(req.Status),
		BuiltIn:   false,
		Remark:    req.Remark,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := global.DB.Create(&dictType).Error; err != nil {
		return res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	invalidateDictCache()
	return nil
}

// UpdateDictType 更新字典类型（内置禁改编码；改编码时级联更新其数据项的 dict_type）
func (s *SystemDictService) UpdateDictType(id uint, req *models.SystemDictTypeReq) error {
	var dictType models.SystemDictType
	if err := global.DB.First(&dictType, id).Error; err != nil {
		return res.NewAppErrorByCode(res.ErrorCodeNotFound)
	}

	updates := map[string]interface{}{
		"dict_name":  req.DictName,
		"status":     normalizeStatus(req.Status),
		"remark":     req.Remark,
		"updated_at": time.Now(),
	}
	newCode := req.DictType
	if newCode != "" && newCode != dictType.DictType {
		if dictType.BuiltIn {
			return res.NewAppError(res.ErrorCodeBusinessError, "内置字典不允许修改类型编码")
		}
		if !dictTypePattern.MatchString(newCode) {
			return res.NewAppError(res.ErrorCodeParamInvalid, "类型编码必须以小写字母开头，只能含小写字母、数字、下划线")
		}
		var count int64
		global.DB.Model(&models.SystemDictType{}).Where("dict_type = ? AND id != ?", newCode, id).Count(&count)
		if count > 0 {
			return res.NewAppError(res.ErrorCodeBusinessError, "类型编码已存在")
		}
		updates["dict_type"] = newCode
	}

	// 编码变更需与数据项的 dict_type 级联更新保持原子；
	// oldCode 先快照——Updates(map) 会把新值回写到 model 结构体，事务内再读就拿不到旧编码了
	oldCode := dictType.DictType
	return global.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&dictType).Updates(updates).Error; err != nil {
			return res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
		}
		if newCode != "" && newCode != oldCode {
			if err := tx.Model(&models.SystemDictData{}).
				Where("dict_type = ?", oldCode).
				Update("dict_type", newCode).Error; err != nil {
				return res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
			}
		}
		invalidateDictCache()
		return nil
	})
}

// DeleteDictType 删除字典类型（内置拒绝；级联删除其数据项）
func (s *SystemDictService) DeleteDictType(id uint) error {
	var dictType models.SystemDictType
	if err := global.DB.First(&dictType, id).Error; err != nil {
		return res.NewAppErrorByCode(res.ErrorCodeNotFound)
	}
	if dictType.BuiltIn {
		return res.NewAppError(res.ErrorCodeBusinessError, "内置字典不允许删除")
	}

	return global.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("dict_type = ?", dictType.DictType).Delete(&models.SystemDictData{}).Error; err != nil {
			return res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
		}
		if err := tx.Delete(&dictType).Error; err != nil {
			return res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
		}
		invalidateDictCache()
		return nil
	})
}

// ==================== 数据项管理 ====================

// ListDictData 某类型全部数据项（管理用，含禁用项，按 sort 排序）
func (s *SystemDictService) ListDictData(dictType string) ([]models.SystemDictData, error) {
	var data []models.SystemDictData
	if err := global.DB.Where("dict_type = ?", dictType).
		Order("dict_sort ASC, id ASC").Find(&data).Error; err != nil {
		return nil, res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	return data, nil
}

// CreateDictData 新增数据项（类型必须存在；同类型内 value 唯一）
func (s *SystemDictService) CreateDictData(req *models.SystemDictDataReq) error {
	var typeCount int64
	global.DB.Model(&models.SystemDictType{}).Where("dict_type = ?", req.DictType).Count(&typeCount)
	if typeCount == 0 {
		return res.NewAppError(res.ErrorCodeBusinessError, "字典类型不存在")
	}
	if err := s.checkValueUnique(req.DictType, req.DictValue, 0); err != nil {
		return err
	}

	now := models.LocalTime(time.Now())
	data := models.SystemDictData{
		DictType:  req.DictType,
		DictLabel: req.DictLabel,
		DictValue: req.DictValue,
		DictSort:  req.DictSort,
		TagType:   req.TagType,
		Status:    normalizeStatus(req.Status),
		BuiltIn:   false, // 内置数据项只能由种子产生
		Remark:    req.Remark,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := global.DB.Create(&data).Error; err != nil {
		return res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	invalidateDictCache()
	return nil
}

// UpdateDictData 更新数据项（内置禁改键值；不允许移动到其他类型）
func (s *SystemDictService) UpdateDictData(id uint, req *models.SystemDictDataReq) error {
	var data models.SystemDictData
	if err := global.DB.First(&data, id).Error; err != nil {
		return res.NewAppErrorByCode(res.ErrorCodeNotFound)
	}
	if data.BuiltIn && req.DictValue != data.DictValue {
		return res.NewAppError(res.ErrorCodeBusinessError, "内置字典项不允许修改键值")
	}
	if !data.BuiltIn && req.DictValue != data.DictValue {
		if err := s.checkValueUnique(data.DictType, req.DictValue, id); err != nil {
			return err
		}
	}

	if err := global.DB.Model(&data).Updates(map[string]interface{}{
		"dict_label": req.DictLabel,
		"dict_value": req.DictValue,
		"dict_sort":  req.DictSort,
		"tag_type":   req.TagType,
		"status":     normalizeStatus(req.Status),
		"remark":     req.Remark,
		"updated_at": time.Now(),
	}).Error; err != nil {
		return res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	invalidateDictCache()
	return nil
}

// DeleteDictData 删除数据项（内置拒绝）
func (s *SystemDictService) DeleteDictData(id uint) error {
	var data models.SystemDictData
	if err := global.DB.First(&data, id).Error; err != nil {
		return res.NewAppErrorByCode(res.ErrorCodeNotFound)
	}
	if data.BuiltIn {
		return res.NewAppError(res.ErrorCodeBusinessError, "内置字典项不允许删除")
	}
	if err := global.DB.Delete(&data).Error; err != nil {
		return res.NewAppErrorWithErr(res.ErrorCodeDBError, res.GetErrorMsg(res.ErrorCodeDBError), err)
	}
	invalidateDictCache()
	return nil
}

// checkValueUnique 同类型内 value 唯一（excludeID 用于编辑时排除自身）
func (s *SystemDictService) checkValueUnique(dictType, value string, excludeID uint) error {
	var count int64
	global.DB.Model(&models.SystemDictData{}).
		Where("dict_type = ? AND dict_value = ? AND id != ?", dictType, value, excludeID).Count(&count)
	if count > 0 {
		return res.NewAppError(res.ErrorCodeBusinessError, "该类型下键值已存在")
	}
	return nil
}

// normalizeStatus 状态归一化：未传/非法值按启用处理（与现网默认一致）
func normalizeStatus(status int) int {
	if status == constants.StatusEnabled || status == constants.StatusDisabled {
		return status
	}
	return constants.StatusEnabled
}

// ==================== 内置字典种子 ====================

// builtinDictSeed 字典种子定义
// BuiltIn=true：内置字典（与 models/constants/dict.go 的取值严格对齐，禁删/禁改编码）
// BuiltIn=false：示范用自定义字典（如 biz_article_status，演示"自定义字典"玩法，可删可改）
type builtinDictSeed struct {
	DictType string
	DictName string
	BuiltIn  bool
	Items    []builtinDictItemSeed
}

type builtinDictItemSeed struct {
	Label string
	Value string
	Tag   string
	Sort  int
}

var builtinDictSeeds = []builtinDictSeed{
	{
		DictType: "sys_user_status", DictName: "用户状态", BuiltIn: true,
		Items: []builtinDictItemSeed{
			{Label: "启用", Value: "1", Tag: "success", Sort: 1},
			{Label: "禁用", Value: "2", Tag: "danger", Sort: 2},
		},
	},
	{
		DictType: "sys_role_status", DictName: "角色状态", BuiltIn: true,
		Items: []builtinDictItemSeed{
			{Label: "启用", Value: "1", Tag: "success", Sort: 1},
			{Label: "禁用", Value: "2", Tag: "danger", Sort: 2},
		},
	},
	{
		DictType: "sys_menu_type", DictName: "菜单类型", BuiltIn: true,
		Items: []builtinDictItemSeed{
			{Label: "目录", Value: "1", Tag: "info", Sort: 1},
			{Label: "菜单", Value: "2", Tag: "primary", Sort: 2},
			{Label: "按钮", Value: "3", Tag: "warning", Sort: 3},
		},
	},
	{
		DictType: "sys_menu_status", DictName: "菜单状态", BuiltIn: true,
		Items: []builtinDictItemSeed{
			{Label: "启用", Value: "1", Tag: "success", Sort: 1},
			{Label: "禁用", Value: "2", Tag: "danger", Sort: 2},
		},
	},
	{
		DictType: "sys_menu_visible", DictName: "菜单可见性", BuiltIn: true,
		Items: []builtinDictItemSeed{
			{Label: "显示", Value: "1", Tag: "success", Sort: 1},
			{Label: "隐藏", Value: "2", Tag: "info", Sort: 2},
		},
	},
	{
		DictType: "sys_log_status", DictName: "日志状态", BuiltIn: true,
		Items: []builtinDictItemSeed{
			{Label: "成功", Value: "1", Tag: "success", Sort: 1},
			{Label: "失败", Value: "2", Tag: "danger", Sort: 2},
		},
	},
	{
		// 自定义字典示范（示例模块「文章管理」使用）：built_in=false，
		// 演示自定义字典与 sys_ 内置字典的区别——可删、可改编码、可增删数据项
		DictType: "biz_article_status", DictName: "文章状态", BuiltIn: false,
		Items: []builtinDictItemSeed{
			{Label: "草稿", Value: "0", Tag: "info", Sort: 1},
			{Label: "已发布", Value: "1", Tag: "success", Sort: 2},
		},
	},
}

// EnsureBuiltinDicts 确保内置字典存在（幂等，-db 迁移与启动兜底共用）：
// 类型/数据项缺失才插入，已存在跳过——用户改过的 label/tag 不被覆盖
func EnsureBuiltinDicts(db *gorm.DB) error {
	now := models.LocalTime(time.Now())
	for _, seed := range builtinDictSeeds {
		var typeCount int64
		if err := db.Model(&models.SystemDictType{}).Where("dict_type = ?", seed.DictType).Count(&typeCount).Error; err != nil {
			return err
		}
		if typeCount == 0 {
			remark := "内置字典（与后端常量对齐）"
			if !seed.BuiltIn {
				remark = "示范用自定义字典（示例模块「文章管理」）"
			}
			dictType := models.SystemDictType{
				DictName:  seed.DictName,
				DictType:  seed.DictType,
				Status:    constants.StatusEnabled,
				BuiltIn:   seed.BuiltIn,
				Remark:    remark,
				CreatedAt: now,
				UpdatedAt: now,
			}
			if err := db.Create(&dictType).Error; err != nil {
				return fmt.Errorf("创建内置字典类型 %s 失败: %v", seed.DictType, err)
			}
			global.Log.Infof("内置字典类型 %s 已初始化", seed.DictType)
		}

		for _, item := range seed.Items {
			var itemCount int64
			if err := db.Model(&models.SystemDictData{}).
				Where("dict_type = ? AND dict_value = ?", seed.DictType, item.Value).
				Count(&itemCount).Error; err != nil {
				return err
			}
			if itemCount > 0 {
				continue
			}
			data := models.SystemDictData{
				DictType:  seed.DictType,
				DictLabel: item.Label,
				DictValue: item.Value,
				DictSort:  item.Sort,
				TagType:   item.Tag,
				Status:    constants.StatusEnabled,
				BuiltIn:   seed.BuiltIn,
				CreatedAt: now,
				UpdatedAt: now,
			}
			if err := db.Create(&data).Error; err != nil {
				return fmt.Errorf("创建内置字典项 %s/%s 失败: %v", seed.DictType, item.Value, err)
			}
		}
	}
	invalidateDictCache()
	return nil
}
