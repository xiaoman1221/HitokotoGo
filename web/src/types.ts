export interface Sentence {
  id: number;
  uuid: string;
  hitokoto: string;
  type: string;
  from: string;
  from_who: string | null;
  creator: string;
  creator_uid: number;
  reviewer: number;
  commit_from: string;
  created_at: string;
  length: number;
}

export interface RuntimeConfig {
  site_name?: string;
  refresh_interval: number;
  background_refresh: boolean;
  background_api: string;
  no_refresh: boolean;
  initial_sentence: Sentence | null;
}

export interface CategoryStat {
  key: string;
  name: string;
  desc: string;
  count: number;
}

export interface Stats {
  total: number;
  bundle_version: string;
  categories: CategoryStat[];
  user_count: number;
  favorite_count: number;
  total_queries: number;
  active_requests: number;
  load_1: number;
  load_5: number;
  load_15: number;
  memory_mb: number;
  goroutines: number;
  uptime_seconds: number;
  request_series: Array<{ timestamp: number; requests: number }>;
}

export interface User {
  id: number;
  username: string;
  email: string;
  role: "user" | "super_admin" | string;
  created_at: string;
}

export interface Session {
  token: string;
  expires_at: string;
  user: User;
}

export interface FavoriteItem {
  uuid: string;
  created_at: string;
  sentence: Sentence | null;
}

export interface SetupStatus {
  setup_required: boolean;
  site_name: string;
}

export interface OAuthProvider {
  name: string;
  display_name: string;
  category?: string;
}

export interface OAuthAccount {
  provider: string;
  nickname: string;
}

export interface OAuthProvidersResponse {
  enabled: boolean;
  providers: OAuthProvider[];
}

export interface APIKeyInfo {
  has_key: boolean;
  prefix?: string;
  api_key?: string;
  created_at?: string;
}

export interface SettingField {
  key: string;
  group: string;
  group_label: string;
  label: string;
  description: string;
  type: "string" | "textarea" | "secret" | "int" | "bool" | "duration" | string;
  value: string;
  default: string;
  sensitive: boolean;
  readonly: boolean;
}

export interface AdminUser {
  id: number;
  username: string;
  email: string;
  role: string;
  created_at: string;
  favorite_count: number;
  api_key_prefix?: string;
  oauth_providers: string[];
}

export interface SyncResult {
  changed: boolean;
  total: number;
  bundle_version: string;
}

export type DisplayMode = "initial" | "normal" | "missing";
