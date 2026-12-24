import { useCallback, useEffect, useMemo, useState } from "react";

import * as api from "../lib/api";
import { useAuthStore } from "../stores/auth";
import type { AdminUser, SettingField } from "../types";

function formatTime(value: string): string {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "-";
  return date.toLocaleString("zh-CN", { hour12: false });
}

interface SettingGroup {
  key: string;
  label: string;
  fields: SettingField[];
}

function groupSettings(fields: SettingField[]): SettingGroup[] {
  const groups: SettingGroup[] = [];
  const index = new Map<string, SettingGroup>();
  for (const field of fields) {
    let group = index.get(field.group);
    if (!group) {
      group = { key: field.group, label: field.group_label || field.group, fields: [] };
      index.set(field.group, group);
      groups.push(group);
    }
    group.fields.push(field);
  }
  return groups;
}

export function AdminPage() {
  const user = useAuthStore((state) => state.user);
  const token = useAuthStore((state) => state.token);
  const hydrated = useAuthStore((state) => state.hydrated);
  const logout = useAuthStore((state) => state.logout);

  const [settings, setSettings] = useState<SettingField[] | null>(null);
  const [users, setUsers] = useState<AdminUser[]>([]);
  const [draft, setDraft] = useState<Record<string, string>>({});
  const [initial, setInitial] = useState<Record<string, string>>({});
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [saveMessage, setSaveMessage] = useState<{ error: boolean; text: string } | null>(null);
  const [syncing, setSyncing] = useState(false);
  const [syncMessage, setSyncMessage] = useState<{ error: boolean; text: string } | null>(null);

  const isSuperAdmin = user?.role === "super_admin";

  useEffect(() => {
    if (hydrated && (!user || !token)) {
      window.location.replace("/login?next=/admin");
    }
  }, [hydrated, token, user]);

  const loadAll = useCallback(async (authToken: string) => {
    setLoading(true);
    setLoadError(null);
    try {
      const [settingsResult, usersResult] = await Promise.all([
        api.fetchAdminSettings(authToken),
        api.fetchAdminUsers(authToken),
      ]);
      const values: Record<string, string> = {};
      for (const field of settingsResult) {
        if (!field.readonly) values[field.key] = field.value;
      }
      setSettings(settingsResult);
      setUsers(usersResult);
      setDraft(values);
      setInitial(values);
    } catch (reason) {
      setLoadError(reason instanceof Error ? reason.message : "后台数据加载失败");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (!hydrated || !token || !isSuperAdmin) return;
    void loadAll(token);
  }, [hydrated, isSuperAdmin, loadAll, token]);

  const groups = useMemo(() => groupSettings(settings ?? []), [settings]);
  const changedValues = useMemo(() => {
    const changed: Record<string, string> = {};
    for (const field of settings ?? []) {
      if (field.readonly) continue;
      const value = draft[field.key] ?? "";
      if (value !== (initial[field.key] ?? "")) changed[field.key] = value;
    }
    return changed;
  }, [draft, initial, settings]);
  const dirtyCount = Object.keys(changedValues).length;

  async function saveSettings() {
    if (!token || dirtyCount === 0) return;
    setSaving(true);
    setSaveMessage(null);
    try {
      const updated = await api.updateAdminSettings(token, changedValues);
      const values: Record<string, string> = {};
      for (const field of updated) {
        if (!field.readonly) values[field.key] = field.value;
      }
      setSettings(updated);
      setDraft(values);
      setInitial(values);
      setSaveMessage({ error: false, text: "设置已保存，并已应用到运行中的服务" });
    } catch (reason) {
      setSaveMessage({ error: true, text: reason instanceof Error ? reason.message : "保存设置失败" });
    } finally {
      setSaving(false);
    }
  }

  async function syncQuotes() {
    if (!token) return;
    setSyncing(true);
    setSyncMessage(null);
    try {
      const result = await api.syncQuotes(token);
      setSyncMessage({
        error: false,
        text: result.changed
          ? `同步完成：bundle v${result.bundle_version}，共 ${result.total} 句`
          : `已是最新：bundle v${result.bundle_version}，共 ${result.total} 句`,
      });
    } catch (reason) {
      setSyncMessage({ error: true, text: reason instanceof Error ? reason.message : "同步句子包失败" });
    } finally {
      setSyncing(false);
    }
  }

  function signOut() {
    logout();
    window.location.assign("/login");
  }

  if (!hydrated || !user || !token) {
    return <main className="account"><p className="loading">正在读取账户…</p></main>;
  }

  if (!isSuperAdmin) {
    return (
      <>
        <header className="site-header">
          <a className="wordmark" href="/">Hitokoto<strong>Go</strong></a>
          <nav className="nav">
            <a href="/"><span>首页</span></a>
            <a href="/favorites"><span>我的收藏</span></a>
            <a href="/" onClick={(event) => { event.preventDefault(); signOut(); }}><span>退出</span></a>
          </nav>
        </header>
        <main className="account">
          <header className="account-hero">
            <p className="kicker mono">Admin&nbsp;//&nbsp;后台管理</p>
            <h1 className="account-title">无访问权限</h1>
            <p className="account-subtitle">后台管理仅对超级管理员开放。</p>
          </header>
          <section className="account-panel notice-panel">
            <p className="account-subtitle">当前账户 {user.username} 的角色为普通用户。</p>
            <div className="form-actions">
              <a className="btn" href="/">返回首页</a>
              <a className="text-link mono" href="/favorites">我的收藏</a>
            </div>
          </section>
        </main>
      </>
    );
  }

  return (
    <>
      <header className="site-header">
        <a className="wordmark" href="/">Hitokoto<strong>Go</strong></a>
        <nav className="nav">
          <a href="/"><span>首页</span></a>
          <a href="/stats"><span>统计</span></a>
          <a href="/favorites"><span>我的收藏</span></a>
          <a href="#" onClick={(event) => { event.preventDefault(); signOut(); }}><span>退出</span></a>
        </nav>
      </header>

      <main className="admin">
        <header className="admin-hero">
          <div>
            <p className="kicker mono">Admin&nbsp;//&nbsp;后台管理</p>
            <h1 className="account-title">系统设置</h1>
            <p className="account-subtitle">{user.username} · {user.email} · 超级管理员 · 设置保存后即时生效，标注为只读的项需通过环境变量修改并重启服务。</p>
          </div>
          <div className="admin-toolbar">
            <button className="btn btn-secondary" type="button" disabled={loading} onClick={() => token && void loadAll(token)}>
              刷新数据
            </button>
          </div>
        </header>

        <div className="admin-stack">
          {loadError && <p className="form-error" role="alert">{loadError}</p>}

          <section className="admin-card">
            <div className="admin-card-head">
              <div>
                <p className="kicker mono">Operations&nbsp;//&nbsp;数据维护</p>
                <h2 className="admin-card-title">句子包同步</h2>
                <p className="admin-card-desc">立即从当前“句子包源地址”下载并重新加载句子数据，无需等待自动更新周期。</p>
              </div>
              <div className="admin-actions">
                <button className="btn" type="button" disabled={syncing} onClick={() => void syncQuotes()}>
                  {syncing ? "正在同步…" : "立即同步句子包"}
                </button>
              </div>
            </div>
            {syncMessage && (
              <p className={`admin-feedback ${syncMessage.error ? "is-error" : ""}`} role="status">{syncMessage.text}</p>
            )}
          </section>

          {loading && !settings ? (
            <p className="loading">正在加载系统设置…</p>
          ) : (
            <>
              {groups.map((group) => (
                <section className="admin-card" key={group.key}>
                  <div className="admin-card-head">
                    <div>
                      <p className="kicker mono">{group.key}&nbsp;//&nbsp;配置</p>
                      <h2 className="admin-card-title">{group.label}</h2>
                    </div>
                  </div>
                  <div className="setting-list">
                    {group.fields.map((field) => {
                      const value = field.readonly ? field.value : draft[field.key] ?? "";
                      return (
                        <div className="setting-row" key={field.key}>
                          <div>
                            <label className="setting-label" htmlFor={`setting-${field.key}`}>{field.label}</label>
                            <span className="setting-key mono">{field.key}</span>
                            {field.description && <p className="setting-desc">{field.description}</p>}
                            {!field.readonly && !field.sensitive && field.default !== "" && (
                              <p className="setting-default mono">默认：{field.default}</p>
                            )}
                          </div>
                          <div className="setting-control">
                            {field.readonly ? (
                              <div className="setting-readonly mono">{field.value || "-"}</div>
                            ) : field.type === "bool" ? (
                              <label className="setting-switch" htmlFor={`setting-${field.key}`}>
                                <input
                                  id={`setting-${field.key}`}
                                  type="checkbox"
                                  checked={value === "true"}
                                  onChange={(event) => setDraft((current) => ({ ...current, [field.key]: event.target.checked ? "true" : "false" }))}
                                />
                                <span>{value === "true" ? "已开启" : "已关闭"}</span>
                              </label>
                            ) : field.type === "textarea" ? (
                              <textarea
                                id={`setting-${field.key}`}
                                className="form-input setting-textarea"
                                rows={3}
                                value={value}
                                placeholder={field.default}
                                onChange={(event) => setDraft((current) => ({ ...current, [field.key]: event.target.value }))}
                              />
                            ) : (
                              <input
                                id={`setting-${field.key}`}
                                className="form-input"
                                type={field.type === "secret" ? "password" : "text"}
                                inputMode={field.type === "int" ? "numeric" : undefined}
                                autoComplete={field.type === "secret" ? "new-password" : "off"}
                                value={value}
                                placeholder={
                                  field.type === "duration" ? "例如 24h / 30m"
                                    : field.type === "int" ? "整数"
                                      : field.default
                                }
                                onChange={(event) => setDraft((current) => ({ ...current, [field.key]: event.target.value }))}
                              />
                            )}
                          </div>
                        </div>
                      );
                    })}
                  </div>
                </section>
              ))}

              <section className="admin-card">
                <div className="admin-card-head">
                  <div>
                    <p className="kicker mono">Settings&nbsp;//&nbsp;保存</p>
                    <h2 className="admin-card-title">应用修改</h2>
                    <p className="admin-card-desc">
                      {dirtyCount > 0 ? `有 ${dirtyCount} 项设置已修改但尚未保存。` : "当前没有未保存的修改。"}
                    </p>
                  </div>
                  <div className="admin-actions">
                    <button className="btn btn-secondary" type="button" disabled={saving || dirtyCount === 0} onClick={() => setDraft(initial)}>
                      放弃修改
                    </button>
                    <button className="btn" type="button" disabled={saving || dirtyCount === 0} onClick={() => void saveSettings()}>
                      {saving ? "正在保存…" : "保存设置"}
                    </button>
                  </div>
                </div>
                {saveMessage && (
                  <p className={`admin-feedback ${saveMessage.error ? "is-error" : ""}`} role="status">{saveMessage.text}</p>
                )}
              </section>
            </>
          )}

          <section className="admin-card">
            <div className="admin-card-head">
              <div>
                <p className="kicker mono">Users&nbsp;//&nbsp;{users.length}&nbsp;个账户</p>
                <h2 className="admin-card-title">用户列表</h2>
                <p className="admin-card-desc">查看所有已注册账户、收藏数量、API Key 前缀与第三方登录绑定情况。</p>
              </div>
            </div>
            {loading && users.length === 0 ? (
              <p className="loading">正在加载用户列表…</p>
            ) : users.length === 0 ? (
              <p className="admin-empty">暂无用户。</p>
            ) : (
              <div className="table-scroll">
                <table className="admin-table">
                  <thead>
                    <tr>
                      <th>用户</th>
                      <th>邮箱</th>
                      <th>角色</th>
                      <th>注册时间</th>
                      <th>收藏</th>
                      <th>API Key</th>
                      <th>第三方绑定</th>
                    </tr>
                  </thead>
                  <tbody>
                    {users.map((item) => (
                      <tr key={item.id}>
                        <td><strong>{item.username}</strong><br /><span className="mono dim">#{item.id}</span></td>
                        <td>{item.email}</td>
                        <td>
                          <span className={`role-badge ${item.role === "super_admin" ? "is-super" : ""}`}>
                            {item.role === "super_admin" ? "超级管理员" : "普通用户"}
                          </span>
                        </td>
                        <td>{formatTime(item.created_at)}</td>
                        <td>{item.favorite_count}</td>
                        <td className="mono">{item.api_key_prefix ? `${item.api_key_prefix}…` : "—"}</td>
                        <td className="mono">{item.oauth_providers.length > 0 ? item.oauth_providers.join(", ") : "—"}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>
        </div>
      </main>
    </>
  );
}
