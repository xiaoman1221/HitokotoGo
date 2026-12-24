import { useEffect, useRef, useState, type FormEvent } from "react";

import * as api from "../lib/api";
import { useAuthStore } from "../stores/auth";
import type { OAuthProvider } from "../types";

function AccountHeader() {
  return (
    <header className="site-header">
      <a className="wordmark" href="/">Hitokoto<strong>Go</strong></a>
      <nav className="nav">
        <a href="/"><span>← 返回</span></a>
      </nav>
    </header>
  );
}

function safeNext(): string {
  const value = new URLSearchParams(window.location.search).get("next");
  return value && value.startsWith("/") && !value.startsWith("//") ? value : "/";
}

function safeNextValue(value: string | null): string {
  return value && value.startsWith("/") && !value.startsWith("//") ? value : "/";
}

function nextQuery(next: string): string {
  return next !== "/" ? `?next=${encodeURIComponent(next)}` : "";
}

export function LoginPage() {
  const login = useAuthStore((state) => state.login);
  const busy = useAuthStore((state) => state.busy);
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(() => new URLSearchParams(window.location.search).get("oauth_error"));
  const [setupRequired, setSetupRequired] = useState<boolean | null>(null);
  const [providers, setProviders] = useState<OAuthProvider[]>([]);
  const next = safeNext();

  useEffect(() => {
    let active = true;
    void api.fetchSetupStatus()
      .then((status) => { if (active) setSetupRequired(status.setup_required); })
      .catch(() => undefined);
    void api.fetchOAuthProviders()
      .then((response) => { if (active && response.enabled) setProviders(response.providers); })
      .catch(() => undefined);
    return () => { active = false; };
  }, []);

  async function submit(event: FormEvent) {
    event.preventDefault();
    setError(null);
    try {
      await login(email, password);
      window.location.assign(next);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "登录失败");
    }
  }

  return (
    <>
      <AccountHeader />
      <main className="account">
        <header className="account-hero">
          <p className="kicker mono">Account&nbsp;//&nbsp;用户管理</p>
          <h1 className="account-title">登录</h1>
          <p className="account-subtitle">登录后可收藏喜欢的句子，并在不同设备间同步。</p>
        </header>
        {setupRequired === true ? (
          <section className="account-panel notice-panel">
            <p className="kicker mono">Setup&nbsp;//&nbsp;系统初始化</p>
            <h2 className="section-title">系统尚未初始化</h2>
            <p className="account-subtitle">请先创建第一个账户，该账户将成为超级管理员，可进入后台配置本系统的全部设置。</p>
            <div className="form-actions">
              <a className="btn" href="/setup">前往初始化</a>
              <a className="text-link mono" href="/">返回首页</a>
            </div>
          </section>
        ) : (
          <section className="account-panel">
            <form className="form-stack" onSubmit={submit}>
              <div className="form-row">
                <label className="mono" htmlFor="login-email">邮箱</label>
                <input id="login-email" className="form-input" type="email" autoComplete="email" required placeholder="you@example.com" value={email} onChange={(event) => setEmail(event.target.value)} />
              </div>
              <div className="form-row">
                <label className="mono" htmlFor="login-password">密码</label>
                <input id="login-password" className="form-input" type="password" autoComplete="current-password" required placeholder="至少 8 位" value={password} onChange={(event) => setPassword(event.target.value)} />
              </div>
              {error && <p className="form-error" role="alert">{error}</p>}
              <div className="form-actions">
                <button className="btn" type="submit" disabled={busy}>{busy ? "正在登录…" : "登录"}</button>
                <a className="text-link mono" href={`/register${nextQuery(next)}`}>没有账户？注册</a>
              </div>
            </form>
            {providers.length > 0 && (
              <div className="oauth-section">
                <div className="oauth-divider"><span className="mono">或使用第三方账号登录</span></div>
                <div className="oauth-buttons">
                  {providers.map((provider) => (
                    <a
                      key={provider.name}
                      className="oauth-button"
                      href={`/api/v1/auth/oauth/start/${encodeURIComponent(provider.name)}?next=${encodeURIComponent(next)}`}
                    >
                      使用 {provider.display_name} 登录
                    </a>
                  ))}
                </div>
              </div>
            )}
          </section>
        )}
      </main>
    </>
  );
}

export function RegisterPage() {
  const register = useAuthStore((state) => state.register);
  const busy = useAuthStore((state) => state.busy);
  const [username, setUsername] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [setupChecked, setSetupChecked] = useState(false);
  const next = safeNext();

  useEffect(() => {
    let active = true;
    void api.fetchSetupStatus()
      .then((status) => {
        if (!active) return;
        if (status.setup_required) {
          window.location.replace("/setup");
          return;
        }
        setSetupChecked(true);
      })
      .catch(() => { if (active) setSetupChecked(true); });
    return () => { active = false; };
  }, []);

  async function submit(event: FormEvent) {
    event.preventDefault();
    setError(null);
    if (password !== confirm) {
      setError("两次输入的密码不一致");
      return;
    }
    try {
      await register(username, email, password);
      window.location.assign(next);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "注册失败");
    }
  }

  return (
    <>
      <AccountHeader />
      <main className="account">
        <header className="account-hero">
          <p className="kicker mono">Account&nbsp;//&nbsp;用户管理</p>
          <h1 className="account-title">创建账户</h1>
          <p className="account-subtitle">使用用户名、邮箱和密码创建一个 HitokotoGo 账户。</p>
        </header>
        {!setupChecked ? (
          <p className="loading">正在读取系统状态…</p>
        ) : (
          <section className="account-panel">
            <form className="form-stack" onSubmit={submit}>
              <div className="form-row">
                <label className="mono" htmlFor="register-username">用户名</label>
                <input id="register-username" className="form-input" autoComplete="username" required minLength={3} maxLength={24} pattern="[A-Za-z0-9_]+" placeholder="3～24 位字母、数字或下划线" value={username} onChange={(event) => setUsername(event.target.value)} />
              </div>
              <div className="form-row">
                <label className="mono" htmlFor="register-email">邮箱</label>
                <input id="register-email" className="form-input" type="email" autoComplete="email" required placeholder="you@example.com" value={email} onChange={(event) => setEmail(event.target.value)} />
              </div>
              <div className="form-row">
                <label className="mono" htmlFor="register-password">密码</label>
                <input id="register-password" className="form-input" type="password" autoComplete="new-password" required minLength={8} maxLength={72} placeholder="至少 8 位" value={password} onChange={(event) => setPassword(event.target.value)} />
              </div>
              <div className="form-row">
                <label className="mono" htmlFor="register-confirm">确认密码</label>
                <input id="register-confirm" className="form-input" type="password" autoComplete="new-password" required minLength={8} maxLength={72} placeholder="再次输入密码" value={confirm} onChange={(event) => setConfirm(event.target.value)} />
              </div>
              {error && <p className="form-error" role="alert">{error}</p>}
              <div className="form-actions">
                <button className="btn" type="submit" disabled={busy}>{busy ? "正在创建…" : "创建账户"}</button>
                <a className="text-link mono" href={`/login${nextQuery(next)}`}>已有账户？登录</a>
              </div>
            </form>
          </section>
        )}
      </main>
    </>
  );
}

export function SetupPage() {
  const setup = useAuthStore((state) => state.setup);
  const busy = useAuthStore((state) => state.busy);
  const [status, setStatus] = useState<"loading" | "required" | "completed">("loading");
  const [username, setUsername] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [error, setError] = useState<string | null>(() => new URLSearchParams(window.location.search).get("oauth_error"));

  useEffect(() => {
    let active = true;
    void api.fetchSetupStatus()
      .then((result) => { if (active) setStatus(result.setup_required ? "required" : "completed"); })
      .catch((reason: unknown) => {
        if (!active) return;
        setStatus("required");
        setError(reason instanceof Error ? reason.message : "读取系统状态失败");
      });
    return () => { active = false; };
  }, []);

  async function submit(event: FormEvent) {
    event.preventDefault();
    setError(null);
    if (password !== confirm) {
      setError("两次输入的密码不一致");
      return;
    }
    try {
      await setup(username, email, password);
      window.location.assign("/admin");
    } catch (reason) {
      const message = reason instanceof Error ? reason.message : "初始化失败";
      setError(message);
      if (reason instanceof api.ApiError && reason.code === "setup_completed") {
        setStatus("completed");
      }
    }
  }

  return (
    <>
      <AccountHeader />
      <main className="account">
        <header className="account-hero">
          <p className="kicker mono">Setup&nbsp;//&nbsp;系统初始化</p>
          <h1 className="account-title">创建超级管理员</h1>
          <p className="account-subtitle">这是系统的第一个账户，将自动获得超级管理员权限，用于配置站点、第三方登录与 API 等全部设置。</p>
        </header>
        {status === "loading" ? (
          <p className="loading">正在读取系统状态…</p>
        ) : status === "completed" ? (
          <section className="account-panel notice-panel">
            <h2 className="section-title">系统已完成初始化</h2>
            <p className="account-subtitle">第一个账户已经创建，不能重复初始化。请登录已有账户，或联系超级管理员。</p>
            <div className="form-actions">
              <a className="btn" href="/login">前往登录</a>
              <a className="text-link mono" href="/">返回首页</a>
            </div>
          </section>
        ) : (
          <section className="account-panel">
            <form className="form-stack" onSubmit={submit}>
              <div className="form-row">
                <label className="mono" htmlFor="setup-username">管理员用户名</label>
                <input id="setup-username" className="form-input" autoComplete="username" required minLength={3} maxLength={24} pattern="[A-Za-z0-9_]+" placeholder="3～24 位字母、数字或下划线" value={username} onChange={(event) => setUsername(event.target.value)} />
              </div>
              <div className="form-row">
                <label className="mono" htmlFor="setup-email">邮箱</label>
                <input id="setup-email" className="form-input" type="email" autoComplete="email" required placeholder="admin@example.com" value={email} onChange={(event) => setEmail(event.target.value)} />
              </div>
              <div className="form-row">
                <label className="mono" htmlFor="setup-password">密码</label>
                <input id="setup-password" className="form-input" type="password" autoComplete="new-password" required minLength={8} maxLength={72} placeholder="至少 8 位" value={password} onChange={(event) => setPassword(event.target.value)} />
              </div>
              <div className="form-row">
                <label className="mono" htmlFor="setup-confirm">确认密码</label>
                <input id="setup-confirm" className="form-input" type="password" autoComplete="new-password" required minLength={8} maxLength={72} placeholder="再次输入密码" value={confirm} onChange={(event) => setConfirm(event.target.value)} />
              </div>
              {error && <p className="form-error" role="alert">{error}</p>}
              <div className="form-actions">
                <button className="btn" type="submit" disabled={busy}>{busy ? "正在创建…" : "完成初始化"}</button>
                <a className="text-link mono" href="/login">已有账户？登录</a>
              </div>
            </form>
          </section>
        )}
      </main>
    </>
  );
}

export function OAuthCallbackPage() {
  const acceptToken = useAuthStore((state) => state.acceptToken);
  const logout = useAuthStore((state) => state.logout);
  const [error, setError] = useState<string | null>(null);
  const started = useRef(false);

  useEffect(() => {
    if (started.current) return;
    started.current = true;
    const params = new URLSearchParams(window.location.hash.replace(/^#/, ""));
    const token = params.get("token");
    const next = safeNextValue(params.get("next"));
    window.history.replaceState(null, "", window.location.pathname);
    if (!token) {
      logout();
      setError("缺少登录令牌，请重新登录");
      return;
    }
    void acceptToken(token)
      .then(() => window.location.replace(next))
      .catch((reason: unknown) => {
        logout();
        setError(reason instanceof Error ? reason.message : "第三方登录失败");
      });
  }, [acceptToken, logout]);

  return (
    <>
      <AccountHeader />
      <main className="account">
        <header className="account-hero">
          <p className="kicker mono">Account&nbsp;//&nbsp;第三方登录</p>
          <h1 className="account-title">正在完成登录</h1>
        </header>
        <section className="account-panel">
          {error ? (
            <>
              <p className="form-error" role="alert">{error}</p>
              <div className="form-actions">
                <a className="btn" href="/login">返回登录</a>
              </div>
            </>
          ) : (
            <p className="loading">正在验证登录信息…</p>
          )}
        </section>
      </main>
    </>
  );
}
