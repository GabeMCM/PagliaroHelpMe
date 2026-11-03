export type Role = "atendente" | "gerente" | "dev";
export type CallStatus = "aberto" | "em_tratamento" | "encerrado";

export interface Call {
  id: string;
  name: string;
  contact: string;
  description: string;
  internal_note?: string;
  category: string;
  status: CallStatus;
  assigned_user_id?: string;
  assigned_user_name?: string;
  help_requested_at?: string;
  help_requested_by_user_name?: string;
  help_request_reason?: string;
  sla_due_at?: string;
  resolved_at?: string;
  resolution_minutes?: number;
  created_at: string;
  updated_at?: string;
}

export interface Message {
  id: string;
  call_id: string;
  author: string;
  text: string;
  timestamp: string;
}

export interface Participant {
  call_id: string;
  user_id: string;
  name: string;
  email: string;
  role: Role;
  created_at: string;
}

export interface AuditEvent {
  id: string;
  actor_user_name?: string;
  action: string;
  metadata?: string;
  created_at: string;
}

export interface CallDetail {
  call: Call;
  messages: Message[];
  participants?: Participant[];
  audit_events?: AuditEvent[];
}

export interface User {
  id: string;
  name: string;
  email: string;
  role: Role;
  active: boolean;
  must_change_password: boolean;
  mfa_enabled: boolean;
  created_at: string;
  last_login_at?: string;
}

export interface DashboardData {
  resolved_total: number;
  resolved_by_user: Array<{ user_id: string; name: string; email: string; total: number }>;
  open_by_category: Array<{ category: string; total: number }>;
  overdue_open: number;
  average_resolution_minutes?: number;
}
