export type RequestStatus = "Draft" | "Pending" | "Approved" | "Rejected";

export interface User {
  name: string;
  email: string;
  full_name: string;
  roles: string[];
  telegram_user_id?: string;
  telegram_chat_id?: string;
  telegram_linked: boolean;
  enabled: boolean;
}

export interface Service {
  code: string;
  name: string;
  category: string;
  active: boolean;
}

export interface ServiceRef {
  code: string;
  name: string;
}

export interface HistoryEntry {
  timestamp: string;
  action: string;
  actor: string;
  source: string;
  comment?: string;
}

export interface AccessRequest {
  id: string;
  request_id: string;
  employee: string;
  employee_name: string;
  requester: string;
  requester_name: string;
  approver: string;
  approver_name: string;
  services: ServiceRef[];
  reason: string;
  start_date: string;
  end_date: string;
  status: RequestStatus;
  created_at: string;
  approved_at?: string;
  rejected_at?: string;
  decision_comment?: string;
  decision_by?: string;
  decision_source?: string;
  telegram_message_id?: string;
  telegram_chat_id?: string;
  notification_sent_at?: string;
  history: HistoryEntry[];
  last_synced_at: string;
  erp_updated_at: string;
  telegram_linked: boolean;
}

export interface StatusCount {
  status: RequestStatus | string;
  count: number | string;
}

export interface TrendPoint {
  date: string;
  created: number | string;
  approved: number | string;
  rejected: number | string;
}

export interface DashboardStats {
  total: number | string;
  pending: number | string;
  approved: number | string;
  rejected: number | string;
  average_approval_hours: number;
  by_status: StatusCount[];
  trend: TrendPoint[];
  last_synced_at?: string;
}

export interface ServiceCount {
  code: string;
  name: string;
  count: number | string;
}

export interface ApproverCount {
  approver: string;
  approver_name: string;
  count: number | string;
  average_hours: number;
}

export interface Analytics {
  by_service: ServiceCount[];
  by_approver: ApproverCount[];
  trend: TrendPoint[];
  average_approval_hours: number;
  total: number | string;
}

export interface ListRequestsResponse {
  requests: AccessRequest[];
  total: number | string;
  page: number;
  page_size: number;
  total_pages: number;
}

export interface ListUsersResponse {
  users: User[];
  total: number | string;
  page: number;
  page_size: number;
}

export interface UpsertUserInput {
  email: string;
  full_name: string;
  password?: string;
  roles: string[];
  telegram_user_id?: string;
  telegram_chat_id?: string;
  enabled: boolean;
}

export interface UpsertUserResponse {
  user: User;
}

export interface ListServicesResponse {
  services: Service[];
}

export interface CreateRequestInput {
  employee: string;
  approver: string;
  services: string[];
  reason: string;
  start_date: string;
  end_date: string;
}

export interface LoginResponse {
  token: string;
  expires_at: string;
  user: User;
}

export interface SessionUser {
  name: string;
  email: string;
  full_name: string;
  roles: string[];
}
