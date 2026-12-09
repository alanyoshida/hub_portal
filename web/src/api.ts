export class ApiError extends Error {
  status: number;
  code: string;
  fields: Record<string, string>;

  constructor(status: number, code: string, message: string, fields: Record<string, string> = {}) {
    super(message);
    this.status = status;
    this.code = code;
    this.fields = fields;
  }
}

// Without a session the gateway answers API calls with 401; the person goes
// through the login and comes back to the page they were on.
export function goToLogin(): Promise<never> {
  const back = window.location.pathname + window.location.search;
  window.location.assign("/_hub/auth/login?return_to=" + encodeURIComponent(back));
  return new Promise<never>(() => {});
}

export async function api<T>(path: string, init: { method?: string; body?: unknown } = {}): Promise<T> {
  const res = await fetch(path, {
    method: init.method ?? "GET",
    credentials: "same-origin",
    headers: init.body === undefined ? { Accept: "application/json" } : { Accept: "application/json", "Content-Type": "application/json" },
    body: init.body === undefined ? undefined : JSON.stringify(init.body),
  });
  if (res.status === 401) {
    return goToLogin();
  }
  const data = await res.json().catch(() => null);
  if (!res.ok) {
    throw new ApiError(
      res.status,
      data?.error ?? "erro",
      data?.mensagem ?? "Não foi possível concluir a operação. Tente de novo.",
      data?.campos ?? {},
    );
  }
  return data as T;
}

export type Status = "pending" | "approved" | "refused" | "disabled";

export interface System {
  id: string;
  protocol: number;
  name: string;
  description: string;
  route: string;
  internal_address: string;
  status: Status;
  owner_group: string | null;
  refusal_reason: string | null;
  has_image: boolean;
  image_version?: number;
  registered_at: string;
  updated_at: string;
}

export interface Me {
  subject: string;
  name: string;
  is_admin: boolean;
  is_owner: boolean;
  owned_systems: { id: string; name: string; route: string }[];
}

export interface PermissionsView {
  published: boolean;
  version: number;
  published_at?: string | null;
  published_by?: string;
  permissions: string[];
}

export interface Role {
  id: string;
  name: string;
  description: string;
  permissions: string[];
  groups: string[];
}

export interface AccessView {
  system: System;
  permissions: PermissionsView;
  roles: Role[];
  can_sync: boolean;
}

export interface LauncherCard {
  id: string;
  name: string;
  description: string;
  route: string;
  /** The system's own address, such as https://cadastro-pets.sistemas.empresa/. */
  url: string;
  has_image: boolean;
  image_version?: number;
  owned: boolean;
}

export interface RegistrationKey {
  id: string;
  name: string;
  created_at: string;
  created_by_name: string;
  revoked_at: string | null;
  last_used_at: string | null;
  system: { id: string; name: string; route: string } | null;
}

export interface RuntimeCredential {
  id: string;
  name: string;
  created_at: string;
  created_by_name: string;
  revoked_at: string | null;
  revoked_by_name: string | null;
  last_used_at: string | null;
}

export interface AuditEntry {
  id: number;
  at: string;
  actor_kind: "pessoa" | "chave" | "operacao";
  actor_id: string;
  actor_name: string;
  action: string;
  target_kind: string;
  target_id: string;
  system_id: string | null;
  before: Record<string, unknown> | null;
  after: Record<string, unknown> | null;
}

export function imageURL(s: { id: string; image_version?: number }): string {
  return `/api/systems/${s.id}/image?v=${s.image_version ?? 0}`;
}

export function readFileAsBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onerror = () => reject(reader.error);
    reader.onload = () => {
      const url = String(reader.result);
      resolve(url.slice(url.indexOf(",") + 1));
    };
    reader.readAsDataURL(file);
  });
}

export interface HubNotification {
  id: number;
  created_at: string;
  sender_kind: "admin" | "system";
  sender_name: string;
  system_id?: string;
  title: string;
  body: string;
  link: string;
  /** The link's full address: at the system's origin, or at the Hub's. */
  url?: string;
  urgent: boolean;
  audience: "all" | "groups" | "people" | "users";
  groups?: string[];
  read: boolean;
}

export interface NotificationState {
  unread: number;
  recent: HubNotification[];
  urgent: HubNotification[];
}

export interface SentNotification {
  id: number;
  created_at: string;
  sender_name: string;
  title: string;
  body: string;
  link: string;
  urgent: boolean;
  audience: "all" | "groups";
  groups: string[] | null;
  reads: number;
}
