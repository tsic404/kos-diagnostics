package diagnostics

import (
	"testing"

	"github.com/tsic404/kosd/pkg/app"
	"github.com/tsic404/kosd/pkg/backup"
	"github.com/tsic404/kosd/pkg/extension"
	"github.com/tsic404/kosd/pkg/volume"
)

// TestNextActionOfKnownConditionType__SuggestsItsKnownRemedy pins the remedy
// each failure condition maps to, so a condition whose controller changed its
// type cannot silently fall through to the generic advice (DIAG-C-1).
func TestNextActionOfKnownConditionType__SuggestsItsKnownRemedy(t *testing.T) {
	remedies := map[string]string{
		app.ConditionCapabilityMissing:        "安装提供所需能力的组件或 Provider，然后重试",
		app.ConditionCapabilityUnsatisfied:    "安装提供所需能力的组件或 Provider，然后重试",
		app.ConditionDefinitionMissing:        "安装或同步应用定义后重试",
		app.ConditionNamespaceMissing:         "创建应用声明的命名空间后重试",
		volume.ConditionClaimBlocked:          "检查声明与存储类的绑定条件",
		volume.ConditionLost:                  "检查绑定节点与后端数据是否恢复",
		volume.ConditionDeletionBlocked:       "先移除仍引用该对象的扩展对象",
		volume.ConditionStorageFull:           "清理磁盘空间后重试",
		backup.ConditionInvalidSpec:           "修正备份策略的字段后重试",
		backup.ConditionNoCoveredObjects:      "调整选择器，使其覆盖至少一个卷",
		backup.ConditionSameFailureDomain:     "把备份目标改到与源卷不同的失败域",
		backup.ConditionQuiesceRequired:       "先停止被备份的应用，或改用非静默一致的备份方式",
		extension.ReasonPackageUnavailable:    "检查并重新安装组件包",
		extension.ReasonPackageMissing:        "检查并重新安装组件包",
		extension.ReasonDigestMismatch:        "检查并重新安装组件包",
		extension.ReasonInvalidDeclaration:    "检查并重新安装组件包",
		extension.ReasonIncompatibleFramework: "升级内核或安装兼容的组件版本",
		extension.ReasonDependencyMissing:     "先安装或启用缺失的依赖组件",
		extension.ReasonDuplicateIdentifier:   "移除标识冲突的组件",
		extension.ReasonContributionFailed:    "修正组件声明后重新安装",
	}
	for condition, want := range remedies {
		if got := nextActionOf(condition); got != want {
			t.Errorf("nextActionOf(%q) = %q, want %q", condition, got, want)
		}
	}
}

// TestNextActionOfUnknownConditionType__NamesTheObjectStateInstead checks that
// a condition this page has no remedy for falls back to the object's own state,
// never to a chain this page does not carry for the kind (DIAG-C-1).
func TestNextActionOfUnknownConditionType__NamesTheObjectStateInstead(t *testing.T) {
	if got := nextActionOf("SomeUnmappedCondition"); got != genericRemedy {
		t.Errorf("nextActionOf of an unmapped condition = %q, want the generic remedy %q", got, genericRemedy)
	}
	if got := nextActionOf(""); got != genericRemedy {
		t.Errorf("nextActionOf of an empty condition = %q, want the generic remedy %q", got, genericRemedy)
	}
}
