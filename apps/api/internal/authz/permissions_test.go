package authz

import "testing"

func TestCompanyRolePermissionMatrix(t *testing.T) {
	tests := []struct {
		name       string
		role       CompanyRole
		permission Permission
		allowed    bool
	}{
		{"owner manages users", RoleOwner, PermissionUsersManage, true},
		{"owner manages products", RoleOwner, PermissionProductsManage, true},
		{"owner manages contacts", RoleOwner, PermissionContactsManage, true},
		{"manager approves expenses", RoleManager, PermissionExpensesApprove, true},
		{"manager manages products", RoleManager, PermissionProductsManage, true},
		{"manager manages contacts", RoleManager, PermissionContactsManage, true},
		{"manager cannot manage users", RoleManager, PermissionUsersManage, false},
		{"manager reviews agent stock", RoleManager, PermissionAgentStockRead, true},
		{"manager confirms agent receipts", RoleManager, PermissionAgentStockConfirm, true},
		{"accountant manages journals", RoleAccountant, PermissionJournalsManage, true},
		{"accountant manages contacts", RoleAccountant, PermissionContactsManage, true},
		{"accountant cannot issue stock", RoleAccountant, PermissionStockIssue, false},
		{"accountant cannot read agent stock", RoleAccountant, PermissionAgentStockRead, false},
		{"warehouse records production", RoleWarehouse, PermissionProductionRecord, true},
		{"warehouse manages products", RoleWarehouse, PermissionProductsManage, true},
		{"warehouse issues agent stock", RoleWarehouse, PermissionStockIssue, true},
		{"warehouse reads agent stock", RoleWarehouse, PermissionAgentStockRead, true},
		{"warehouse cannot confirm agent receipts", RoleWarehouse, PermissionAgentStockConfirm, false},
		{"warehouse cannot manage contacts", RoleWarehouse, PermissionContactsManage, false},
		{"agent confirms own stock receipt", RoleAgent, PermissionAgentStockConfirm, true},
		{"agent reads own stock", RoleAgent, PermissionAgentStockRead, true},
		{"agent cannot issue company stock", RoleAgent, PermissionStockIssue, false},
		{"warehouse cannot approve production", RoleWarehouse, PermissionProductionApprove, false},
		{"agent records own sales", RoleAgent, PermissionSalesRecord, true},
		{"agent reads products", RoleAgent, PermissionProductsRead, true},
		{"agent reads and creates scoped contacts", RoleAgent, PermissionContactsManage, true},
		{"agent cannot manage products", RoleAgent, PermissionProductsManage, false},
		{"agent cannot read company reports", RoleAgent, PermissionReportsRead, false},
		{"viewer reads dashboard", RoleViewer, PermissionDashboardRead, true},
		{"viewer cannot record expenses", RoleViewer, PermissionExpensesRecord, false},
		{"viewer cannot manage contacts", RoleViewer, PermissionContactsManage, false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if allowed := HasCompanyPermission(test.role, test.permission); allowed != test.allowed {
				t.Fatalf("permission %q for role %q = %t, want %t", test.permission, test.role, allowed, test.allowed)
			}
		})
	}
}

func TestPlatformSuperAdminIsSeparateFromCompanyRoles(t *testing.T) {
	if !HasPlatformPermission(PlatformSuperAdmin, PermissionPlatformManage) {
		t.Fatal("expected superadmin to manage platform settings")
	}
	if HasPlatformPermission(PlatformUser, PermissionPlatformManage) {
		t.Fatal("ordinary platform user must not manage platform settings")
	}
	if HasCompanyPermission(CompanyRole(PlatformSuperAdmin), PermissionDashboardRead) {
		t.Fatal("platform superadmin must not implicitly access company data")
	}
}
