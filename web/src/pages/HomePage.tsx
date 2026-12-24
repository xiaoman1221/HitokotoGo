import { useEffect, useRef, useState, type CSSProperties } from "react";

import { applyBackground } from "../lib/background";
import { useAuthStore } from "../stores/auth";
import { useFavoritesStore } from "../stores/favorites";
import { useQuoteStore } from "../stores/quote";
import type { Sentence } from "../types";

interface DisplaySentence {
  text: string;
  meta: string;
}

function normalizeSentence(data: Sentence): DisplaySentence {
  const text = data.hitokoto || "此刻无言，静待下一句。";
  const fromParts = [data.from, data.from_who, data.creator].filter(Boolean);
  return { text, meta: fromParts.length > 0 ? `—— ${fromParts.join(" / ")}` : "—— HitokotoGo" };
}

function textScale(length: number): number {
  if (length <= 12) return 1;
  if (length <= 24) return 0.85;
  if (length <= 40) return 0.72;
  if (length <= 64) return 0.62;
  return 0.55;
}

function textLineHeight(scale: number): number {
  return 1.22 + (1 - scale) * 0.18;
}

function typingInterval(length: number): number {
  if (length <= 12) return 20;
  if (length <= 28) return 14;
  if (length <= 48) return 10;
  return 8;
}

function backspaceInterval(length: number): number {
  return length > 40 ? 7 : 10;
}

export function HomePage() {
  const config = useQuoteStore((state) => state.config);
  const sentence = useQuoteStore((state) => state.sentence);
  const mode = useQuoteStore((state) => state.mode);
  const sequence = useQuoteStore((state) => state.sequence);
  const error = useQuoteStore((state) => state.error);
  const initialize = useQuoteStore((state) => state.initialize);
  const loadQuote = useQuoteStore((state) => state.loadQuote);
  const user = useAuthStore((state) => state.user);
  const token = useAuthStore((state) => state.token);
  const favoriteIds = useFavoritesStore((state) => state.ids);
  const toggleFavorite = useFavoritesStore((state) => state.toggle);

  const [displayText, setDisplayText] = useState("正在加载一言…");
  const [metaText, setMetaText] = useState("请稍候");
  const [metaOpacity, setMetaOpacity] = useState(1);
  const [scale, setScale] = useState(1);
  const [lineHeightValue, setLineHeightValue] = useState(1.22);
  const [dynamicTip, setDynamicTip] = useState<string | null>(null);
  const currentText = useRef(displayText);
  const backgroundStarted = useRef(false);

  const refreshInterval = config?.refresh_interval ?? 5000;
  const noRefresh = config?.no_refresh ?? false;
  const backgroundApi = config?.background_api || "https://t.alcy.cc/pc";
  const isFavorite = sentence ? favoriteIds.includes(sentence.uuid) : false;

  async function handleFavorite() {
    if (!sentence || !token) return;
    try {
      await toggleFavorite(sentence, token);
    } catch (reason) {
      console.error("收藏操作失败", reason);
    }
  }

  function updateText(value: string) {
    currentText.current = value;
    setDisplayText(value);
  }

  useEffect(() => {
    void initialize();
  }, [initialize]);

  useEffect(() => {
    if (!config || backgroundStarted.current) return;
    backgroundStarted.current = true;
    void applyBackground(backgroundApi);
  }, [backgroundApi, config]);

  useEffect(() => {
    let intervalTimer: number | null = null;
    let refreshTimer: number | null = null;

    const clearTimers = () => {
      if (intervalTimer !== null) window.clearInterval(intervalTimer);
      if (refreshTimer !== null) window.clearTimeout(refreshTimer);
    };

    if (error) {
      updateText("句子加载失败");
      setMetaText("请检查服务或稍后重试");
      setMetaOpacity(1);
      refreshTimer = window.setTimeout(() => void loadQuote(), refreshInterval);
      return clearTimers;
    }

    if (mode === "missing") {
      updateText("句子未找到");
      setMetaText("请检查 UUID 是否正确");
      setMetaOpacity(1);
      return clearTimers;
    }

    if (!sentence || mode === null) return clearTimers;
    const normalized = normalizeSentence(sentence);

    const typeText = (onComplete?: () => void) => {
      const characters = Array.from(normalized.text);
      let index = 0;
      let built = "";
      updateText("");
      if (characters.length === 0) {
        onComplete?.();
        return;
      }
      intervalTimer = window.setInterval(() => {
        built += characters[index] ?? "";
        updateText(built);
        index++;
        if (index >= characters.length) {
          if (intervalTimer !== null) window.clearInterval(intervalTimer);
          intervalTimer = null;
          onComplete?.();
        }
      }, typingInterval(normalized.text.length));
    };

    const displaySentence = (onComplete?: () => void) => {
      const nextScale = textScale(normalized.text.length);
      setScale(nextScale);
      setLineHeightValue(textLineHeight(nextScale));
      if (config?.background_refresh) void applyBackground(backgroundApi);
      setMetaText(normalized.meta);
      setMetaOpacity(1);
      typeText(onComplete);
    };

    const onTyped = () => {
      if (mode !== "normal") return;
      const reading = normalized.text.length * 280;
      const dwell = Math.max(refreshInterval, Math.min(reading, 12000));
      const seconds = Math.max(1, Math.round(dwell / 1000));
      setDynamicTip(`每 ${seconds} 秒自动刷新一句`);
      refreshTimer = window.setTimeout(() => void loadQuote(), dwell);
    };

    if (mode === "initial") {
      displaySentence();
      return clearTimers;
    }

    setMetaOpacity(0);
    const characters = Array.from(currentText.current);
    if (characters.length === 0) {
      displaySentence(onTyped);
      return clearTimers;
    }
    let remaining = characters.length;
    intervalTimer = window.setInterval(() => {
      remaining--;
      updateText(characters.slice(0, remaining).join(""));
      if (remaining <= 0) {
        if (intervalTimer !== null) window.clearInterval(intervalTimer);
        intervalTimer = null;
        displaySentence(onTyped);
      }
    }, backspaceInterval(characters.length));

    return clearTimers;
  }, [backgroundApi, config, error, loadQuote, mode, refreshInterval, sentence, sequence]);

  const quoteStyle = {
    "--quote-scale": String(scale),
    "--quote-lh": String(lineHeightValue),
  } as CSSProperties;
  const defaultTip = `每 ${Math.max(1, Math.round(refreshInterval / 1000))} 秒自动刷新一句`;

  return (
    <>
      <div className="edge" aria-hidden="true">Hitokoto&nbsp;//&nbsp;API&nbsp;v2</div>

      <header className="site-header">
        <a className="wordmark" href="/">Hitokoto<strong>Go</strong></a>
        <nav className="nav">
          <a href="/stats"><span>统计</span></a>
          <a href="/docs"><span>文档</span></a>
          {user?.role === "super_admin" && <a href="/admin"><span>后台</span></a>}
          <a href={user ? "/favorites" : "/login"}><span>{user ? user.username : "登录"}</span></a>
          <a href="https://github.com/xiaoman1221/HitokotoGo" target="_blank" rel="noopener noreferrer"><span>Code</span><span className="arrow">↗</span></a>
          <a href="https://www.yhdzz.cn/" target="_blank" rel="noopener noreferrer"><span>博客</span><span className="arrow">↗</span></a>
        </nav>
      </header>

      <main className="stage">
        <p id="quote-text" className="quote-text" style={quoteStyle}>{displayText}</p>
        <div id="quote-meta" className="quote-meta" style={{ opacity: metaOpacity }}>
          {metaText}
          {user && sentence && mode !== "missing" && (
            <button className={`quote-favorite ${isFavorite ? "is-active" : ""}`} type="button" onClick={() => void handleFavorite()}>
              {isFavorite ? "已收藏" : "收藏"}
            </button>
          )}
        </div>
      </main>

      <footer className="site-footer">
        <div className="footer-meta">
          <span className="mono">HitokotoGo</span>
          <span className="sep">/</span>
          <span id="bottom-tip" className="mono" style={noRefresh ? { display: "none" } : undefined}>{dynamicTip ?? defaultTip}</span>
        </div>
        <button id="bg-refresh-btn" className="btn" type="button" onClick={() => void applyBackground(backgroundApi)}>换图</button>
      </footer>
    </>
  );
}
