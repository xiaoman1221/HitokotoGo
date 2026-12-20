import { useEffect } from "react";

import swaggerBundleUrl from "swagger-ui-dist/swagger-ui-bundle.js?url";
import swaggerCssUrl from "swagger-ui-dist/swagger-ui.css?url";
import swaggerPresetUrl from "swagger-ui-dist/swagger-ui-standalone-preset.js?url";

interface SwaggerBundle {
  (config: Record<string, unknown>): unknown;
  presets: { apis: unknown };
}

declare global {
  interface Window {
    SwaggerUIBundle?: SwaggerBundle;
    SwaggerUIStandalonePreset?: unknown;
  }
}

let swaggerAssets: Promise<void> | null = null;

function loadScript(source: string): Promise<void> {
  return new Promise((resolve, reject) => {
    const existing = document.querySelector<HTMLScriptElement>(`script[data-swagger="${source}"]`);
    if (existing?.dataset.loaded === "true") {
      resolve();
      return;
    }
    const script = existing ?? document.createElement("script");
    script.dataset.swagger = source;
    script.src = source;
    script.onload = () => {
      script.dataset.loaded = "true";
      resolve();
    };
    script.onerror = () => reject(new Error(`加载失败: ${source}`));
    if (!existing) document.head.appendChild(script);
  });
}

function loadSwagger(): Promise<void> {
  if (swaggerAssets) return swaggerAssets;
  if (!document.querySelector('link[data-swagger-css="true"]')) {
    const stylesheet = document.createElement("link");
    stylesheet.rel = "stylesheet";
    stylesheet.href = swaggerCssUrl;
    stylesheet.dataset.swaggerCss = "true";
    document.head.appendChild(stylesheet);
  }
  swaggerAssets = (async () => {
    await loadScript(swaggerBundleUrl);
    await loadScript(swaggerPresetUrl);
  })()
    .catch((reason: unknown) => {
      swaggerAssets = null;
      throw reason;
    });
  return swaggerAssets;
}

export function DocsPage() {
  useEffect(() => {
    let active = true;
    let restoreMatchMedia: (() => void) | null = null;
    void loadSwagger()
      .then(() => {
        if (!active || !window.SwaggerUIBundle) return;
        // Swagger 的独立布局会在挂载时读取系统深色模式；文档站固定使用主站浅色主题。
        const nativeMatchMedia = window.matchMedia;
        const lightMatchMedia = ((query: string) => {
          const result = nativeMatchMedia.call(window, query);
          if (query !== "(prefers-color-scheme: dark)") return result;
          return new Proxy(result, {
            get(target, property) {
              if (property === "matches") return false;
              const value = Reflect.get(target, property, target);
              return typeof value === "function" ? value.bind(target) : value;
            },
          });
        }) as typeof window.matchMedia;
        restoreMatchMedia = () => {
          if (window.matchMedia === lightMatchMedia) window.matchMedia = nativeMatchMedia;
        };
        window.matchMedia = lightMatchMedia;
        document.documentElement.classList.remove("dark-mode");
        try {
          window.SwaggerUIBundle({
            url: "/openapi.yaml",
            dom_id: "#swagger-ui",
            deepLinking: true,
            presets: [window.SwaggerUIBundle.presets.apis, window.SwaggerUIStandalonePreset],
            layout: "StandaloneLayout",
          });
        } catch (reason) {
          restoreMatchMedia();
          throw reason;
        }
      })
      .catch((reason: unknown) => console.error(reason));
    return () => {
      active = false;
      restoreMatchMedia?.();
    };
  }, []);

  return (
    <>
      <header className="site-header">
        <a className="wordmark" href="/">Hitokoto<strong>Go</strong></a>
        <nav className="nav">
          <a href="/"><span>← 返回</span></a>
        </nav>
      </header>

      <main className="docs">
        <p className="kicker mono">API&nbsp;//&nbsp;OpenAPI 3.0</p>
        <h1 className="docs-title">接口文档</h1>
        <div id="swagger-ui" />
      </main>
    </>
  );
}
