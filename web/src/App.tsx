import { useEffect, useLayoutEffect } from "react";

import { AdminPage } from "./pages/AdminPage";
import { LoginPage, OAuthCallbackPage, RegisterPage, SetupPage } from "./pages/AuthPages";
import { DocsPage } from "./pages/DocsPage";
import { FavoritesPage } from "./pages/FavoritesPage";
import { HomePage } from "./pages/HomePage";
import { StatsPage } from "./pages/StatsPage";
import { useAuthStore } from "./stores/auth";
import { useFavoritesStore } from "./stores/favorites";

type Page = "home" | "stats" | "docs" | "login" | "register" | "setup" | "oauth-callback" | "favorites" | "admin";

function pageFromPath(pathname: string): Page {
  if (pathname === "/stats") return "stats";
  if (pathname === "/docs") return "docs";
  if (pathname === "/login") return "login";
  if (pathname === "/register") return "register";
  if (pathname === "/setup") return "setup";
  if (pathname === "/oauth/callback") return "oauth-callback";
  if (pathname === "/favorites") return "favorites";
  if (pathname === "/admin") return "admin";
  return "home";
}

const accountPages: Page[] = ["login", "register", "setup", "oauth-callback", "favorites", "admin"];

const pageTitles: Record<Page, string> = {
  home: "HitokotoGo - 小满1221",
  stats: "统计 - HitokotoGo",
  docs: "API 文档 - HitokotoGo",
  login: "登录 - HitokotoGo",
  register: "注册 - HitokotoGo",
  setup: "系统初始化 - HitokotoGo",
  "oauth-callback": "第三方登录 - HitokotoGo",
  favorites: "我的收藏 - HitokotoGo",
  admin: "后台管理 - HitokotoGo",
};

export default function App() {
  const page = pageFromPath(window.location.pathname);
  const hydrate = useAuthStore((state) => state.hydrate);
  const user = useAuthStore((state) => state.user);
  const token = useAuthStore((state) => state.token);
  const loadFavorites = useFavoritesStore((state) => state.load);

  useEffect(() => {
    // OAuth 回调页会直接写入新令牌，避免旧令牌校验覆盖新登录状态。
    if (page !== "oauth-callback") void hydrate();
  }, [hydrate, page]);
  useEffect(() => {
    if (page !== "oauth-callback" && token && user) void loadFavorites(token, user.id).catch(() => undefined);
  }, [loadFavorites, page, token, user]);

  useLayoutEffect(() => {
    document.documentElement.className = page === "home" ? "index-page" : page === "stats" ? "stats-page" : accountPages.includes(page) ? "account-page" : "";
    document.body.className = page === "docs" ? "docs-page" : "";
    document.title = pageTitles[page];
  }, [page]);

  if (page === "stats") return <StatsPage />;
  if (page === "docs") return <DocsPage />;
  if (page === "login") return <LoginPage />;
  if (page === "register") return <RegisterPage />;
  if (page === "setup") return <SetupPage />;
  if (page === "oauth-callback") return <OAuthCallbackPage />;
  if (page === "favorites") return <FavoritesPage />;
  if (page === "admin") return <AdminPage />;
  return <HomePage />;
}
