package authz

type CompanyRole string
type PlatformRole string
type Permission string

const (
	RoleOwner      CompanyRole = "owner"
	RoleManager    CompanyRole = "manager"
	RoleAccountant CompanyRole = "accountant"
	RoleWarehouse  CompanyRole = "warehouse"
	RoleAgent      CompanyRole = "agent"
	RoleViewer     CompanyRole = "viewer"

	PlatformUser       PlatformRole = "user"
	PlatformSuperAdmin PlatformRole = "super_admin"
)

const (
	PermissionDashboardRead      Permission = "dashboard.read"
	PermissionReportsRead        Permission = "reports.read"
	PermissionStockRead          Permission = "stock.read"
	PermissionProductionRecord   Permission = "production.record"
	PermissionProductionApprove  Permission = "production.approve"
	PermissionStockIssue         Permission = "stock.issue"
	PermissionStockAdjust        Permission = "stock.adjust"
	PermissionStockCount         Permission = "stock.count"
	PermissionAgentStockRead     Permission = "agent_stock.read"
	PermissionAgentStockConfirm  Permission = "agent_stock.confirm"
	PermissionSalesRecord        Permission = "sales.record"
	PermissionSalesReadOwn       Permission = "sales.read_own"
	PermissionReturnsRecord      Permission = "returns.record"
	PermissionReturnsConfirm     Permission = "returns.confirm"
	PermissionRemittancesRecord  Permission = "remittances.record"
	PermissionRemittancesConfirm Permission = "remittances.confirm"
	PermissionPaymentsRecord     Permission = "payments.record"
	PermissionExpensesRecord     Permission = "expenses.record"
	PermissionExpensesApprove    Permission = "expenses.approve"
	PermissionJournalsManage     Permission = "journals.manage"
	PermissionAccountsManage     Permission = "accounts.manage"
	PermissionContactsRead       Permission = "contacts.read"
	PermissionContactsManage     Permission = "contacts.manage"
	PermissionProductsRead       Permission = "products.read"
	PermissionProductsManage     Permission = "products.manage"
	PermissionPeriodsManage      Permission = "periods.manage"
	PermissionUsersManage        Permission = "users.manage"
	PermissionAuditRead          Permission = "audit.read"

	PermissionPlatformManage Permission = "platform.manage"
)

var companyPermissions = map[CompanyRole]map[Permission]struct{}{
	RoleOwner: permissionSet(
		PermissionDashboardRead,
		PermissionReportsRead,
		PermissionProductsRead,
		PermissionProductsManage,
		PermissionStockRead,
		PermissionProductionRecord,
		PermissionProductionApprove,
		PermissionStockIssue,
		PermissionStockAdjust,
		PermissionStockCount,
		PermissionAgentStockRead,
		PermissionAgentStockConfirm,
		PermissionSalesRecord,
		PermissionSalesReadOwn,
		PermissionReturnsRecord,
		PermissionReturnsConfirm,
		PermissionRemittancesRecord,
		PermissionRemittancesConfirm,
		PermissionPaymentsRecord,
		PermissionExpensesRecord,
		PermissionExpensesApprove,
		PermissionJournalsManage,
		PermissionAccountsManage,
		PermissionContactsRead,
		PermissionContactsManage,
		PermissionPeriodsManage,
		PermissionUsersManage,
		PermissionAuditRead,
	),
	RoleManager: permissionSet(
		PermissionDashboardRead,
		PermissionReportsRead,
		PermissionProductsRead,
		PermissionContactsRead,
		PermissionContactsManage,
		PermissionProductsManage,
		PermissionStockRead,
		PermissionProductionRecord,
		PermissionProductionApprove,
		PermissionStockIssue,
		PermissionStockAdjust,
		PermissionStockCount,
		PermissionAgentStockRead,
		PermissionAgentStockConfirm,
		PermissionSalesRecord,
		PermissionReturnsRecord,
		PermissionReturnsConfirm,
		PermissionRemittancesRecord,
		PermissionRemittancesConfirm,
		PermissionPaymentsRecord,
		PermissionExpensesRecord,
		PermissionExpensesApprove,
		PermissionAuditRead,
	),
	RoleAccountant: permissionSet(
		PermissionDashboardRead,
		PermissionReportsRead,
		PermissionProductsRead,
		PermissionContactsRead,
		PermissionContactsManage,
		PermissionPaymentsRecord,
		PermissionExpensesRecord,
		PermissionJournalsManage,
		PermissionAccountsManage,
		PermissionAuditRead,
	),
	RoleWarehouse: permissionSet(
		PermissionProductsRead,
		PermissionProductsManage,
		PermissionStockRead,
		PermissionProductionRecord,
		PermissionStockIssue,
		PermissionAgentStockRead,
		PermissionReturnsConfirm,
		PermissionExpensesRecord,
	),
	RoleAgent: permissionSet(
		PermissionProductsRead,
		PermissionContactsRead,
		PermissionContactsManage,
		PermissionAgentStockRead,
		PermissionAgentStockConfirm,
		PermissionSalesReadOwn,
		PermissionSalesRecord,
		PermissionReturnsRecord,
		PermissionRemittancesRecord,
	),
	RoleViewer: permissionSet(
		PermissionDashboardRead,
		PermissionReportsRead,
		PermissionProductsRead,
	),
}

func HasCompanyPermission(role CompanyRole, permission Permission) bool {
	_, allowed := companyPermissions[role][permission]
	return allowed
}

func HasPlatformPermission(role PlatformRole, permission Permission) bool {
	return role == PlatformSuperAdmin && permission == PermissionPlatformManage
}

func permissionSet(permissions ...Permission) map[Permission]struct{} {
	set := make(map[Permission]struct{}, len(permissions))
	for _, permission := range permissions {
		set[permission] = struct{}{}
	}
	return set
}
