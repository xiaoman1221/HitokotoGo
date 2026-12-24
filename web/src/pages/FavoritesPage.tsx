import { useEffect, useRef, useState } from "react";

import * as api from "../lib/api";
import { useAuthStore } from "../stores/auth";
import { useFavoritesStore } from "../stores/favorites";
import type { APIKeyInfo } from "../types";

function formatTime(value: string): string {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "-";
  return date.toLocaleString("zh-CN", { hour12: false });
}

function APIKeyPanel({ token }: { token: string }) {
  const [info, setInfo] = useState<APIKeyInfo | null>(null);
  const [revealed, setRevealed] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [message, setMessage] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    let active = true;
    void api.fetchAPIKeyInfo(token)
      .then((result) => { if (active) setInfo(result); })
      .catch((reason: unknown) => { if (active) setError(reason instanceof Error ? reason.message : "读取 API Key 失败"); });
    return () => { active = false; };
  }, [token]);

  async function generate() {
    if (info?.has_key && !window.confirm("重新生成后旧 API Key 将立即失效，确定继续吗？")) return;
    setBusy(true);
    setError(null);
    setMessage(null);
    setCopied(false);
    try {
      const result = await api.generateAPIKey(token);
      setInfo(result);
      setRevealed(result.api_key ?? null);
      setMessage("新的 API Key 已生成，请立即复制保存；关闭页面后将无法再次查看完整密钥。");
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "生成 API Key 失败");
    } finally {
      setBusy(false);
    }
  }

  async function revoke() {
    if (!window.confirm("撤销后使用该 API Key 的请求将立即返回 401，确定撤销吗？")) return;
    setBusy(true);
    setError(null);
    setMessage(null);
    try {
      await api.revokeAPIKey(token);
      setInfo({ has_key: false });
      setRevealed(null);
      setMessage("API Key 已撤销");
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "撤销 API Key 失败");
    } finally {
      setBusy(false);
    }
  }

  async function copyKey() {
    if (!revealed) return;
    try {
      await navigator.clipboard.writeText(revealed);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      setError("复制失败，请手动选中密钥后复制");
    }
  }

  return (
    <section className="account-panel api-key-panel">
      <p className="kicker mono">API&nbsp;//&nbsp;个人密钥</p>
      <h2 className="section-title">API Key</h2>
      <p className="account-subtitle">
        调用句子接口时携带个人 API Key，系统会优先从你的收藏中筛选符合分类与字数条件的句子；没有匹配的收藏时照常随机返回。每位用户仅有一个有效密钥，完整密钥只在生成时显示一次。
      </p>
      {error && <p className="form-error" role="alert">{error}</p>}
      {message && <p className="form-notice" role="status">{message}</p>}
      {revealed && (
        <div className="api-key-revealed">
          <code className="api-key-value">{revealed}</code>
          <button className="btn" type="button" onClick={() => void copyKey()}>{copied ? "已复制" : "复制密钥"}</button>
        </div>
      )}
      {info === null && !error ? (
        <p className="loading">正在读取 API Key…</p>
      ) : info?.has_key ? (
        <div className="api-key-status">
          <div>
            <span className="kicker mono">当前密钥前缀</span>
            <p className="api-key-prefix mono">{info.prefix ?? "hkg_"}••••••••</p>
            {info.created_at && <p className="favorite-source">创建于 {formatTime(info.created_at)}</p>}
          </div>
          <div className="api-key-actions">
            <button className="btn btn-secondary" type="button" disabled={busy} onClick={() => void generate()}>
              重新生成
            </button>
            <button className="btn btn-danger" type="button" disabled={busy} onClick={() => void revoke()}>
              撤销密钥
            </button>
          </div>
        </div>
      ) : info ? (
        <div className="api-key-status">
          <p className="favorite-source">尚未创建 API Key。</p>
          <button className="btn" type="button" disabled={busy} onClick={() => void generate()}>
            {busy ? "正在生成…" : "生成 API Key"}
          </button>
        </div>
      ) : null}
      <details className="api-key-usage">
        <summary className="mono">调用方式</summary>
        <pre className="api-key-code">{`GET /v2?key=YOUR_API_KEY
GET /v2?key=YOUR_API_KEY&c=a&min_length=5&max_length=30

curl -H "X-API-Key: YOUR_API_KEY" "https://your-site/v2"

# 也可使用 Authorization: Bearer YOUR_API_KEY 或 api_key 查询参数`}</pre>
      </details>
    </section>
  );
}

export function FavoritesPage() {
  const user = useAuthStore((state) => state.user);
  const token = useAuthStore((state) => state.token);
  const hydrated = useAuthStore((state) => state.hydrated);
  const logout = useAuthStore((state) => state.logout);
  const items = useFavoritesStore((state) => state.items);
  const loading = useFavoritesStore((state) => state.loading);
  const load = useFavoritesStore((state) => state.load);
  const remove = useFavoritesStore((state) => state.remove);
  const reset = useFavoritesStore((state) => state.reset);
  const [error, setError] = useState<string | null>(null);
  const leaving = useRef(false);

  useEffect(() => {
    if (hydrated && (!user || !token) && !leaving.current) window.location.replace("/login?next=/favorites");
  }, [hydrated, token, user]);

  useEffect(() => {
    if (!token || !user) return;
    void load(token, user.id).catch((reason: unknown) => setError(reason instanceof Error ? reason.message : "收藏加载失败"));
  }, [load, token, user]);

  async function removeItem(uuid: string) {
    if (!token) return;
    try {
      await remove(uuid, token);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "取消收藏失败");
    }
  }

  function signOut() {
    leaving.current = true;
    logout();
    reset();
    window.location.assign("/");
  }

  if (!hydrated || !user || !token) {
    return <main className="account"><p className="loading">正在读取账户…</p></main>;
  }

  return (
    <>
      <header className="site-header">
        <a className="wordmark" href="/">Hitokoto<strong>Go</strong></a>
        <nav className="nav">
          <a href="/"><span>首页</span></a>
          <a href="/stats"><span>统计</span></a>
          {user.role === "super_admin" && <a href="/admin"><span>后台</span></a>}
          <a href="#" onClick={(event) => { event.preventDefault(); signOut(); }}><span>退出</span></a>
        </nav>
      </header>
      <main className="account">
        <header className="account-hero">
          <p className="kicker mono">Account&nbsp;//&nbsp;用户管理</p>
          <h1 className="account-title">我的收藏</h1>
          <p className="account-subtitle">{user.username} · {user.email} · 共 {items.length} 句</p>
        </header>
        <div className="account-stack">
          <APIKeyPanel token={token} />
          <section className="account-panel">
            <p className="kicker mono">Favorites&nbsp;//&nbsp;收藏列表</p>
            <h2 className="section-title">已收藏的句子</h2>
            {error && <p className="form-error" role="alert">{error}</p>}
            {loading && items.length === 0 ? (
              <p className="loading">正在加载收藏…</p>
            ) : items.length === 0 ? (
              <p className="loading">还没有收藏。回到首页，点击当前句子旁的“收藏”即可保存。</p>
            ) : (
              <div className="favorite-list">
                {items.map((item) => (
                  <article className="favorite-item" key={item.uuid}>
                    {item.sentence ? (
                      <div>
                        <p className="favorite-quote">{item.sentence.hitokoto}</p>
                        <p className="favorite-source">—— {[item.sentence.from, item.sentence.from_who, item.sentence.creator].filter(Boolean).join(" / ") || "HitokotoGo"}</p>
                      </div>
                    ) : (
                      <p className="favorite-source">该句子已从当前句子包移除</p>
                    )}
                    <button className="favorite-remove" type="button" onClick={() => void removeItem(item.uuid)}>取消收藏</button>
                  </article>
                ))}
              </div>
            )}
          </section>
        </div>
      </main>
    </>
  );
}
