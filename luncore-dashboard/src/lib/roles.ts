// Frontend role/capability map — a UX convenience layer only. The backend
// (CBS Phase 2/pkg/auth) is the real authorization boundary; hiding a nav
// item here never substitutes for a permission check server-side. This
// exists purely so each of the 6 staff roles gets a dashboard that reflects
// what they actually do, instead of every role seeing an identical layout.
//
// Mirrors the role semantics documented in CBS Phase 2/pkg/auth/auth.go.

export type StaffRole = 'executive' | 'head_of_operations' | 'branch_manager' | 'second_signatory' | 'teller' | 'staff';

export type DashboardVariant = 'executive' | 'operations' | 'branch' | 'checker' | 'teller' | 'readonly';

export interface RoleProfile {
  role: StaffRole;
  label: string;
  scope: 'Bank-wide' | 'Branch';
  canApprove: boolean;
  canInitiate: boolean;
  /** Nav item `to` paths this role has no use for and shouldn't see cluttering the sidebar. */
  hiddenNavPaths: string[];
  dashboardVariant: DashboardVariant;
}

const ROLE_PROFILES: Record<StaffRole, RoleProfile> = {
  executive: {
    role: 'executive',
    label: 'Executive',
    scope: 'Bank-wide',
    canApprove: true,
    canInitiate: false,
    hiddenNavPaths: [],
    dashboardVariant: 'executive',
  },
  head_of_operations: {
    role: 'head_of_operations',
    label: 'Head of Operations',
    scope: 'Bank-wide',
    canApprove: true,
    canInitiate: true,
    hiddenNavPaths: [],
    dashboardVariant: 'operations',
  },
  branch_manager: {
    role: 'branch_manager',
    label: 'Branch Manager',
    scope: 'Branch',
    canApprove: true,
    canInitiate: true,
    hiddenNavPaths: [],
    dashboardVariant: 'branch',
  },
  second_signatory: {
    role: 'second_signatory',
    label: 'Second Signatory',
    scope: 'Branch',
    canApprove: true,
    canInitiate: false,
    hiddenNavPaths: ['/products'],
    dashboardVariant: 'checker',
  },
  teller: {
    role: 'teller',
    label: 'Teller',
    scope: 'Branch',
    canApprove: false,
    canInitiate: true,
    hiddenNavPaths: ['/approvals', '/products'],
    dashboardVariant: 'teller',
  },
  staff: {
    role: 'staff',
    label: 'Staff',
    scope: 'Branch',
    canApprove: false,
    canInitiate: false,
    hiddenNavPaths: ['/approvals'],
    dashboardVariant: 'readonly',
  },
};

const DEFAULT_PROFILE = ROLE_PROFILES.staff;

export function getRoleProfile(role: string | null | undefined): RoleProfile {
  if (!role) return DEFAULT_PROFILE;
  return ROLE_PROFILES[role as StaffRole] ?? DEFAULT_PROFILE;
}

export function isNavVisible(role: string | null | undefined, path: string): boolean {
  return !getRoleProfile(role).hiddenNavPaths.includes(path);
}

export function roleLabel(role: string | null | undefined): string {
  return getRoleProfile(role).label;
}
