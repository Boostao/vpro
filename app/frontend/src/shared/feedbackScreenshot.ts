export type ScreenshotCaptureMethod = 'screen-capture' | 'viewport-canvas' | 'clipboard-paste';

export interface CapturedScreenshot {
  blob: Blob;
  dataUrl: string;
  width: number;
  height: number;
  byteLength: number;
  method: ScreenshotCaptureMethod;
  filename: string;
}

export type ScreenshotCaptureResult =
  { ok: true; screenshot: CapturedScreenshot } | { ok: false; cancelled?: boolean; error: string };

const MAX_CAPTURE_WIDTH = 1600;
const MAX_CAPTURE_HEIGHT = 1200;

export function computeScaledDimensions(
  rawWidth: number,
  rawHeight: number,
  maxWidth = MAX_CAPTURE_WIDTH,
  maxHeight = MAX_CAPTURE_HEIGHT
): { width: number; height: number } {
  const w = Math.max(1, Math.round(Number.isFinite(rawWidth) ? rawWidth : 1));
  const h = Math.max(1, Math.round(Number.isFinite(rawHeight) ? rawHeight : 1));
  const scale = Math.min(1, maxWidth / w, maxHeight / h);
  return {
    width: Math.max(1, Math.round(w * scale)),
    height: Math.max(1, Math.round(h * scale)),
  };
}

export function formatScreenshotBytes(byteLength: number): string {
  if (!Number.isFinite(byteLength) || byteLength <= 0) return '0 B';
  if (byteLength < 1024) return `${Math.round(byteLength)} B`;
  const kb = byteLength / 1024;
  if (kb < 1024) return `${kb >= 100 ? kb.toFixed(0) : kb.toFixed(1)} KB`;
  return `${(kb / 1024).toFixed(1)} MB`;
}

export function buildScreenshotFilename(now: Date = new Date()): string {
  const pad = (n: number) => String(n).padStart(2, '0');
  const stamp = `${now.getUTCFullYear()}${pad(now.getUTCMonth() + 1)}${pad(now.getUTCDate())}-${pad(now.getUTCHours())}${pad(now.getUTCMinutes())}${pad(now.getUTCSeconds())}`;
  return `vpro-feedback-screenshot-${stamp}.png`;
}

function blobToDataUrl(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => {
      if (typeof reader.result === 'string') {
        resolve(reader.result);
      } else {
        reject(new Error('Could not read screenshot preview.'));
      }
    };
    reader.onerror = () => reject(reader.error ?? new Error('Could not read screenshot preview.'));
    reader.readAsDataURL(blob);
  });
}

function canvasToPngBlob(canvas: HTMLCanvasElement): Promise<Blob> {
  return new Promise((resolve, reject) => {
    try {
      canvas.toBlob((blob) => {
        if (blob) {
          resolve(blob);
        } else {
          reject(new Error('Screenshot canvas export returned empty data.'));
        }
      }, 'image/png');
    } catch (cause) {
      reject(cause);
    }
  });
}

async function createCapturedScreenshot(
  blob: Blob,
  width: number,
  height: number,
  method: ScreenshotCaptureMethod
): Promise<CapturedScreenshot> {
  const dataUrl = await blobToDataUrl(blob);
  return {
    blob,
    dataUrl,
    width,
    height,
    byteLength: blob.size,
    method,
    filename: buildScreenshotFilename(),
  };
}

function loadImage(src: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const img = new Image();
    img.onload = () => resolve(img);
    img.onerror = () => reject(new Error('Could not decode captured image.'));
    img.src = src;
  });
}

async function captureViaDisplayMedia(): Promise<ScreenshotCaptureResult> {
  if (
    typeof navigator === 'undefined' ||
    !navigator.mediaDevices ||
    typeof navigator.mediaDevices.getDisplayMedia !== 'function' ||
    typeof document === 'undefined'
  ) {
    return { ok: false, error: 'Screen capture API unavailable.' };
  }

  let stream: MediaStream | null = null;
  try {
    const constraints = {
      video: { displaySurface: 'browser' },
      audio: false,
      preferCurrentTab: true,
    } as DisplayMediaStreamOptions;
    stream = await navigator.mediaDevices.getDisplayMedia(constraints);
    const video = document.createElement('video');
    video.muted = true;
    video.playsInline = true;
    video.srcObject = stream;

    await new Promise<void>((resolve, reject) => {
      const timeout = setTimeout(() => reject(new Error('Timed out waiting for screen capture frame.')), 4000);
      video.onloadedmetadata = () => {
        void video
          .play()
          .then(() => {
            requestAnimationFrame(() => {
              clearTimeout(timeout);
              resolve();
            });
          })
          .catch((err) => {
            clearTimeout(timeout);
            reject(err);
          });
      };
      video.onerror = () => {
        clearTimeout(timeout);
        reject(new Error('Failed to read screen capture video stream.'));
      };
    });

    const rawW = video.videoWidth || window.innerWidth || 1280;
    const rawH = video.videoHeight || window.innerHeight || 720;
    const { width, height } = computeScaledDimensions(rawW, rawH);

    const canvas = document.createElement('canvas');
    canvas.width = width;
    canvas.height = height;
    const ctx = canvas.getContext('2d');
    if (!ctx) {
      return { ok: false, error: 'Canvas rendering context unavailable.' };
    }
    ctx.drawImage(video, 0, 0, width, height);
    const blob = await canvasToPngBlob(canvas);
    const screenshot = await createCapturedScreenshot(blob, width, height, 'screen-capture');
    return { ok: true, screenshot };
  } catch (cause) {
    const errName =
      cause && typeof cause === 'object' && 'name' in cause ? String((cause as { name?: unknown }).name) : '';
    if (errName === 'AbortError' || errName === 'NotAllowedError') {
      return {
        ok: false,
        cancelled: true,
        error: 'Screen capture was cancelled or blocked.',
      };
    }
    return {
      ok: false,
      error: cause instanceof Error ? cause.message : 'Screen capture failed.',
    };
  } finally {
    if (stream) {
      for (const track of stream.getTracks()) {
        try {
          track.stop();
        } catch {
          // Ignore track teardown errors.
        }
      }
    }
  }
}

async function captureVisibleCanvasFallback(): Promise<ScreenshotCaptureResult> {
  if (typeof document === 'undefined' || typeof window === 'undefined') {
    return { ok: false, error: 'Document viewport unavailable.' };
  }

  const vw = Math.max(320, Math.round(window.innerWidth || 1280));
  const vh = Math.max(240, Math.round(window.innerHeight || 720));
  const { width, height } = computeScaledDimensions(vw, vh);

  // First try SVG foreignObject snapshot of the active viewport (with modal stripped).
  try {
    const clone = document.body.cloneNode(true) as HTMLElement;
    for (const node of clone.querySelectorAll('[data-feedback-modal], script, iframe')) {
      node.remove();
    }
    for (const pw of clone.querySelectorAll<HTMLInputElement>('input[type="password"]')) {
      pw.value = '';
      pw.setAttribute('value', '');
    }

    const origCanvases = Array.from(document.body.querySelectorAll('canvas'));
    const clonedCanvases = Array.from(clone.querySelectorAll('canvas'));
    for (let i = 0; i < Math.min(origCanvases.length, clonedCanvases.length); i += 1) {
      try {
        const dataUrl = origCanvases[i].toDataURL('image/png');
        const img = document.createElement('img');
        img.src = dataUrl;
        img.style.width = `${origCanvases[i].clientWidth || origCanvases[i].width}px`;
        img.style.height = `${origCanvases[i].clientHeight || origCanvases[i].height}px`;
        clonedCanvases[i].replaceWith(img);
      } catch {
        // Ignore tainted canvases during inline replacement.
      }
    }

    const serializer = new XMLSerializer();
    const xhtml = serializer.serializeToString(clone);
    const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${vw}" height="${vh}"><foreignObject width="100%" height="100%">${xhtml}</foreignObject></svg>`;
    const svgBlob = new Blob([svg], { type: 'image/svg+xml;charset=utf-8' });
    const svgUrl = URL.createObjectURL(svgBlob);
    try {
      const img = await loadImage(svgUrl);
      const canvas = document.createElement('canvas');
      canvas.width = width;
      canvas.height = height;
      const ctx = canvas.getContext('2d');
      if (ctx) {
        ctx.fillStyle = '#f2f4f6';
        ctx.fillRect(0, 0, width, height);
        ctx.drawImage(img, 0, 0, width, height);
        const blob = await canvasToPngBlob(canvas);
        const screenshot = await createCapturedScreenshot(blob, width, height, 'viewport-canvas');
        return { ok: true, screenshot };
      }
    } finally {
      URL.revokeObjectURL(svgUrl);
    }
  } catch {
    // Fall through to direct visible canvas compositing.
  }

  // Second fallback: composite any readable on-screen <canvas> (e.g. map/chart view).
  try {
    const readableCanvases = Array.from(document.querySelectorAll('canvas')).filter((el) => {
      if (el.closest('[data-feedback-modal]')) return false;
      const rect = el.getBoundingClientRect();
      return rect.width > 16 && rect.height > 16;
    });
    if (readableCanvases.length > 0) {
      const canvas = document.createElement('canvas');
      canvas.width = width;
      canvas.height = height;
      const ctx = canvas.getContext('2d');
      if (ctx) {
        ctx.fillStyle = '#f2f4f6';
        ctx.fillRect(0, 0, width, height);
        const scaleX = width / vw;
        const scaleY = height / vh;
        let drewAny = false;
        for (const sourceCanvas of readableCanvases) {
          const rect = sourceCanvas.getBoundingClientRect();
          try {
            ctx.drawImage(
              sourceCanvas,
              rect.left * scaleX,
              rect.top * scaleY,
              rect.width * scaleX,
              rect.height * scaleY
            );
            drewAny = true;
          } catch {
            // Skip tainted canvas.
          }
        }
        if (drewAny) {
          const blob = await canvasToPngBlob(canvas);
          const screenshot = await createCapturedScreenshot(blob, width, height, 'viewport-canvas');
          return { ok: true, screenshot };
        }
      }
    }
  } catch {
    // Fall through to friendly manual screenshot guidance.
  }

  return {
    ok: false,
    error:
      'Automatic screenshot capture is blocked by this window. Take a screenshot with Win+Shift+S, Cmd+Shift+4, or Print Screen, then press Ctrl+V here or directly in GitHub Issues.',
  };
}

export async function captureAppScreenshot(): Promise<ScreenshotCaptureResult> {
  if (
    typeof navigator !== 'undefined' &&
    navigator.mediaDevices &&
    typeof navigator.mediaDevices.getDisplayMedia === 'function'
  ) {
    const displayRes = await captureViaDisplayMedia();
    if (displayRes.ok) {
      return displayRes;
    }
    if (displayRes.cancelled) {
      // Fall back to viewport capture only if display capture is unsupported;
      // if the user explicitly dismissed the picker, return a calm status note.
      return {
        ok: false,
        cancelled: true,
        error:
          'Screen capture was cancelled. You can retry, or take a system screenshot (Win+Shift+S / Cmd+Shift+4) and paste it here with Ctrl+V.',
      };
    }
  }
  return captureVisibleCanvasFallback();
}

export async function readScreenshotFromClipboardEvent(event: ClipboardEvent): Promise<ScreenshotCaptureResult | null> {
  const items = event.clipboardData?.items;
  if (!items) return null;
  for (let i = 0; i < items.length; i += 1) {
    const item = items[i];
    if (item && item.type.startsWith('image/')) {
      const file = item.getAsFile();
      if (!file) continue;
      try {
        const dataUrl = await blobToDataUrl(file);
        const img = await loadImage(dataUrl);
        const { width, height } = computeScaledDimensions(img.naturalWidth || 800, img.naturalHeight || 600);
        const canvas = document.createElement('canvas');
        canvas.width = width;
        canvas.height = height;
        const ctx = canvas.getContext('2d');
        if (!ctx) return { ok: false, error: 'Could not prepare pasted screenshot.' };
        ctx.drawImage(img, 0, 0, width, height);
        const pngBlob = await canvasToPngBlob(canvas);
        const screenshot = await createCapturedScreenshot(pngBlob, width, height, 'clipboard-paste');
        return { ok: true, screenshot };
      } catch {
        return { ok: false, error: 'Could not read the pasted screenshot image.' };
      }
    }
  }
  return null;
}

export async function copyScreenshotToClipboard(screenshot: CapturedScreenshot): Promise<boolean> {
  if (
    typeof navigator === 'undefined' ||
    !navigator.clipboard ||
    typeof navigator.clipboard.write !== 'function' ||
    typeof ClipboardItem === 'undefined'
  ) {
    return false;
  }
  try {
    const item = new ClipboardItem({ 'image/png': screenshot.blob });
    await navigator.clipboard.write([item]);
    return true;
  } catch {
    return false;
  }
}

export function downloadScreenshotPng(screenshot: CapturedScreenshot): boolean {
  if (typeof document === 'undefined' || typeof URL === 'undefined' || typeof URL.createObjectURL !== 'function') {
    return false;
  }
  const objectUrl = URL.createObjectURL(screenshot.blob);
  const anchor = document.createElement('a');
  anchor.href = objectUrl;
  anchor.download = screenshot.filename || buildScreenshotFilename();
  anchor.rel = 'noopener';
  anchor.style.display = 'none';
  const parent = document.body ?? document.documentElement;
  parent?.appendChild(anchor);
  try {
    anchor.click();
    return true;
  } finally {
    anchor.remove();
    setTimeout(() => {
      try {
        URL.revokeObjectURL(objectUrl);
      } catch {
        // Ignore cleanup errors.
      }
    }, 1000);
  }
}

export async function copyPlainTextToClipboard(text: string): Promise<boolean> {
  try {
    if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    // Fall back to temporary textarea selection below.
  }
  if (typeof document === 'undefined') return false;
  const area = document.createElement('textarea');
  area.value = text;
  area.setAttribute('readonly', '');
  area.style.position = 'fixed';
  area.style.opacity = '0';
  document.body?.appendChild(area);
  try {
    area.select();
    return document.execCommand('copy');
  } catch {
    return false;
  } finally {
    area.remove();
  }
}

interface BrowserSpeechRecognitionAlternative {
  transcript: string;
}

interface BrowserSpeechRecognitionResult {
  isFinal: boolean;
  length: number;
  [index: number]: BrowserSpeechRecognitionAlternative;
}

interface BrowserSpeechRecognitionEvent {
  resultIndex: number;
  results: {
    length: number;
    [index: number]: BrowserSpeechRecognitionResult;
  };
}

interface BrowserSpeechRecognition {
  lang: string;
  continuous: boolean;
  interimResults: boolean;
  onresult: ((event: BrowserSpeechRecognitionEvent) => void) | null;
  onerror: ((event: { error?: string }) => void) | null;
  onend: (() => void) | null;
  start: () => void;
  stop: () => void;
}

type BrowserSpeechRecognitionCtor = new () => BrowserSpeechRecognition;

export interface VoiceDictationSession {
  stop: () => void;
}

function getSpeechRecognitionCtor(): BrowserSpeechRecognitionCtor | null {
  if (typeof window === 'undefined') return null;
  const win = window as unknown as {
    SpeechRecognition?: BrowserSpeechRecognitionCtor;
    webkitSpeechRecognition?: BrowserSpeechRecognitionCtor;
  };
  return win.SpeechRecognition ?? win.webkitSpeechRecognition ?? null;
}

export function isVoiceDictationSupported(): boolean {
  return getSpeechRecognitionCtor() !== null;
}

export function startVoiceDictation(callbacks: {
  onTranscript: (text: string) => void;
  onError: (message: string) => void;
  onEnd: () => void;
}): VoiceDictationSession | null {
  const Ctor = getSpeechRecognitionCtor();
  if (!Ctor) return null;
  try {
    const instance = new Ctor();
    instance.lang = 'en-CA';
    instance.continuous = true;
    instance.interimResults = false;

    instance.onresult = (event) => {
      const parts: string[] = [];
      for (let i = event.resultIndex; i < event.results.length; i += 1) {
        const res = event.results[i];
        if (res?.isFinal && res[0]?.transcript) {
          const chunk = res[0].transcript.trim();
          if (chunk) parts.push(chunk);
        }
      }
      if (parts.length > 0) callbacks.onTranscript(parts.join(' '));
    };

    instance.onerror = (event) => {
      const code = event?.error || 'unknown';
      callbacks.onError(
        code === 'not-allowed'
          ? 'Microphone permission was denied.'
          : 'Voice dictation could not listen in this window.'
      );
    };

    instance.onend = () => {
      callbacks.onEnd();
    };

    instance.start();
    return {
      stop: () => {
        try {
          instance.onresult = null;
          instance.onerror = null;
          instance.onend = null;
          instance.stop();
        } catch {
          // Ignore teardown errors.
        }
      },
    };
  } catch {
    callbacks.onError('Voice dictation could not start in this window.');
    return null;
  }
}
