import { useState, type FormEvent } from "react";

import { useAuthStore } from "../stores/auth";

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

export function LoginPage() {
  const login = useAuthStore((state) => state.login);
  const busy = useAuthStore((state) => state.busy);
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const next = safeNext();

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
              <a className="text-link mono" href={`/register${next !== "/" ? `?next=${encodeURIComponent(next)}` : ""}`}>没有账户？注册</a>
            </div>
          </form>
        </section>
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
  const next = safeNext();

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
              <a className="text-link mono" href={`/login${next !== "/" ? `?next=${encodeURIComponent(next)}` : ""}`}>已有账户？登录</a>
            </div>
          </form>
        </section>
      </main>
    </>
  );
}
