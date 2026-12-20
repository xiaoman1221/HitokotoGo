import { useEffect, useLayoutEffect } from "react";

import { LoginPage, RegisterPage } from "./pages/AuthPages";
import { DocsPage } from "./pages/DocsPage";
import { FavoritesPage } from "./pages/FavoritesPage";
import { HomePage } from "./pages/HomePage";
import { StatsPage } from "./pages/StatsPage";
import { useAuthStore } from "./stores/auth";
import { useFavoritesStore } from "./stores/favorites";

type Page = "home" | "stats" | "docs" | "login" | "register" | "favorites";

function pageFromPath(pathname: string): Page {
  if (pathname === "/stats") return "stats";
  if (pathname === "/docs") return "docs";
  if (pathname === "/login") return "login";
  if (pathname === "/register") return "register";
  if (pathname === "/favorites") return "favorites";
  return "home";
}

export default function App() {
  const page = pageFromPath(window.location.pathname);
  const hydrate = useAuthStore((state) => state.hydrate);
  const user = useAuthStore((state) => state.user);
  const token = useAuthStore((state) => state.token);
  const loadFavorites = useFavoritesStore((state) => state.load);

  useEffect(() => { void hydrate(); }, [hydrate]);
  useEffect(() => {
    if (token && user) void loadFavorites(token, user.id).catch(() => undefined);
  }, [loadFavorites, token, user]);

  useLayoutEffect(() => {
    document.documentElement.className = page === "home" ? "index-page" : page === "stats" ? "stats-page" : ["login", "register", "favorites"].includes(page) ? "account-page" : "";
    document.body.className = page === "docs" ? "docs-page" : "";
    document.title = page === "home" ? "HitokotoGo - 小满1221" : page === "stats" ? "统计 - HitokotoGo" : page === "docs" ? "API 文档 - HitokotoGo" : page === "login" ? "登录 - HitokotoGo" : page === "register" ? "注册 - HitokotoGo" : page === "favorites" ? "我的收藏 - HitokotoGo" : "HitokotoGo";
  }, [page]);

  if (page === "stats") return <StatsPage />;
  if (page === "docs") return <DocsPage />;
  if (page === "login") return <LoginPage />;
  if (page === "register") return <RegisterPage />;
  if (page === "favorites") return <FavoritesPage />;
  return <HomePage />;
}
