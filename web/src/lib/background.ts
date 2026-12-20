let requestSequence = 0;
let canvas: HTMLCanvasElement | null = null;
let context: CanvasRenderingContext2D | null = null;

function loadImage(source: string, withCORS: boolean): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const image = new Image();
    if (withCORS) image.crossOrigin = "anonymous";
    image.onload = () => resolve(image);
    image.onerror = () => reject(new Error("load failed"));
    image.src = source;
  });
}

async function sampleBrightness(source: string): Promise<number | null> {
  try {
    let image: HTMLImageElement;
    try {
      image = await loadImage(source, true);
    } catch {
      image = await loadImage(source, false);
    }
    canvas ??= Object.assign(document.createElement("canvas"), { width: 32, height: 32 });
    context ??= canvas.getContext("2d");
    if (!context) return null;
    context.clearRect(0, 0, canvas.width, canvas.height);
    context.drawImage(image, 0, 0, 32, 32);
    const pixels = context.getImageData(0, 0, 32, 32).data;
    let sum = 0;
    for (let i = 0; i < pixels.length; i += 4) {
      sum += 0.299 * (pixels[i] ?? 0) + 0.587 * (pixels[i + 1] ?? 0) + 0.114 * (pixels[i + 2] ?? 0);
    }
    return sum / (pixels.length / 4);
  } catch {
    return null;
  }
}

export async function applyBackground(url: string): Promise<void> {
  const requestId = ++requestSequence;
  const source = url + (url.includes("?") ? "&" : "?") + "t=" + Date.now();
  document.body.style.backgroundImage = `url("${source}")`;
  document.body.classList.add("has-bg");

  const brightness = await sampleBrightness(source);
  if (requestId !== requestSequence) return;
  document.body.classList.remove("text-on-light", "text-on-dark");
  if (brightness == null) return;
  document.body.classList.add(brightness >= 140 ? "text-on-light" : "text-on-dark");
}
