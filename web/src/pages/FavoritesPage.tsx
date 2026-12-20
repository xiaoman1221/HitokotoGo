import { useEffect, useRef, useState } from "react";

import { useAuthStore } from "../stores/auth";
import { useFavoritesStore } from "../stores/favorites";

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
          <a href="#" onClick={(event) => { event.preventDefault(); signOut(); }}><span>退出</span></a>
        </nav>
      </header>
      <main className="account">
        <header className="account-hero">
          <p className="kicker mono">Account&nbsp;//&nbsp;用户管理</p>
          <h1 className="account-title">我的收藏</h1>
          <p className="account-subtitle">{user.username} · {user.email} · 共 {items.length} 句</p>
        </header>
        <section className="account-panel">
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
      </main>
    </>
  );
}
