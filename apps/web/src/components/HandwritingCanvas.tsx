import { useCallback, useEffect, useRef, useState } from 'react';
import { isValidStroke, normalizeCanvasPoint } from '../domain/geometry';
import { getHandwritingGuideBadge } from '../domain/pdcaSession';
import type { HandwritingGuideMode, StrokePoint } from '../types/api';

interface HandwritingCanvasProps {
  targetChar: string;
  guideMode: HandwritingGuideMode;
  expectedStrokes?: number;
  submitting?: boolean;
  feedback?: string;
  onSubmit: (strokes: StrokePoint[][], imageDataUrl: string) => void;
}

function drawStrokePath(
  ctx: CanvasRenderingContext2D,
  pts: StrokePoint[],
  width: number,
  height: number,
) {
  const first = pts[0];
  const end = pts[pts.length - 1];
  if (!isValidStroke(pts) || !first || !end) return;

  ctx.beginPath();
  ctx.moveTo(first.x * width, first.y * height);
  for (let i = 1; i < pts.length; i++) {
    const pt = pts[i];
    if (pt) {
      ctx.lineTo(pt.x * width, pt.y * height);
    }
  }
  ctx.stroke();

  ctx.save();
  ctx.fillStyle = '#fde047';
  ctx.beginPath();
  ctx.arc(end.x * width, end.y * height, 6, 0, Math.PI * 2);
  ctx.fill();
  ctx.restore();
}

function renderStrokesToCanvas(
  canvas: HTMLCanvasElement,
  strokes: StrokePoint[][],
  activeStroke: StrokePoint[] | null,
  targetChar: string,
  guideMode: HandwritingGuideMode,
  includeGuide: boolean,
) {
  const ctx = canvas.getContext('2d');
  if (!ctx) return;

  const w = canvas.width;
  const h = canvas.height;
  ctx.clearRect(0, 0, w, h);

  ctx.fillStyle = '#fffafc';
  ctx.fillRect(0, 0, w, h);

  ctx.save();
  ctx.strokeStyle = '#f3d1e3';
  ctx.lineWidth = 2;
  ctx.setLineDash([8, 8]);
  ctx.beginPath();
  ctx.moveTo(w / 2, 16);
  ctx.lineTo(w / 2, h - 16);
  ctx.moveTo(16, h / 2);
  ctx.lineTo(w - 16, h / 2);
  ctx.stroke();
  ctx.restore();

  if (includeGuide && guideMode !== 'blank') {
    ctx.save();
    ctx.fillStyle =
      guideMode === 'trace' ? 'rgba(244, 114, 182, 0.28)' : 'rgba(244, 114, 182, 0.12)';
    ctx.font = `bold ${Math.floor(w * 0.68)}px "Hiragino Maru Gothic ProN", "Noto Sans JP", sans-serif`;
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    ctx.fillText(targetChar, w / 2, h / 2 + 10);
    ctx.restore();
  }

  const grad = ctx.createLinearGradient(0, 0, w, h);
  grad.addColorStop(0, '#ff4f9a');
  grad.addColorStop(0.5, '#a855f7');
  grad.addColorStop(1, '#38bdf8');

  ctx.lineCap = 'round';
  ctx.lineJoin = 'round';
  ctx.lineWidth = 18;
  ctx.strokeStyle = grad;

  for (const st of strokes) {
    drawStrokePath(ctx, st, w, h);
  }
  if (activeStroke) {
    drawStrokePath(ctx, activeStroke, w, h);
  }
}

export function HandwritingCanvas({
  targetChar,
  guideMode,
  expectedStrokes,
  submitting = false,
  feedback,
  onSubmit,
}: HandwritingCanvasProps) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const strokesRef = useRef<StrokePoint[][]>([]);
  const activeStrokeRef = useRef<StrokePoint[] | null>(null);
  const activePointerIdRef = useRef<number | null>(null);
  const rafRef = useRef<number | null>(null);
  const [strokeCount, setStrokeCount] = useState(0);

  const scheduleRedraw = useCallback(() => {
    if (rafRef.current !== null) return;
    rafRef.current = window.requestAnimationFrame(() => {
      rafRef.current = null;
      if (!canvasRef.current) return;
      renderStrokesToCanvas(
        canvasRef.current,
        strokesRef.current,
        activeStrokeRef.current,
        targetChar,
        guideMode,
        true,
      );
    });
  }, [targetChar, guideMode]);

  useEffect(() => {
    strokesRef.current = [];
    activeStrokeRef.current = null;
    activePointerIdRef.current = null;
    setStrokeCount(0);
    if (canvasRef.current) {
      renderStrokesToCanvas(canvasRef.current, [], null, targetChar, guideMode, true);
    }
    return () => {
      if (rafRef.current !== null) {
        window.cancelAnimationFrame(rafRef.current);
        rafRef.current = null;
      }
    };
  }, [targetChar, guideMode]);

  const toNormPoint = (e: React.PointerEvent<HTMLCanvasElement>): StrokePoint =>
    normalizeCanvasPoint(e.clientX, e.clientY, e.currentTarget.getBoundingClientRect());

  const handlePointerDown = (e: React.PointerEvent<HTMLCanvasElement>) => {
    if (activePointerIdRef.current !== null) return;
    activePointerIdRef.current = e.pointerId;
    e.currentTarget.setPointerCapture(e.pointerId);
    activeStrokeRef.current = [toNormPoint(e)];
    scheduleRedraw();
  };

  const handlePointerMove = (e: React.PointerEvent<HTMLCanvasElement>) => {
    if (activePointerIdRef.current !== e.pointerId || !activeStrokeRef.current) return;
    activeStrokeRef.current.push(toNormPoint(e));
    scheduleRedraw();
  };

  const finishActiveStroke = (e: React.PointerEvent<HTMLCanvasElement>) => {
    if (activePointerIdRef.current !== e.pointerId) return;
    activePointerIdRef.current = null;
    const finished = activeStrokeRef.current;
    activeStrokeRef.current = null;
    if (finished && isValidStroke(finished)) {
      strokesRef.current = [...strokesRef.current, finished];
      setStrokeCount(strokesRef.current.length);
    }
    scheduleRedraw();
  };

  const handleClear = () => {
    strokesRef.current = [];
    activeStrokeRef.current = null;
    activePointerIdRef.current = null;
    setStrokeCount(0);
    if (canvasRef.current) {
      renderStrokesToCanvas(canvasRef.current, [], null, targetChar, guideMode, true);
    }
  };

  const handleDone = () => {
    const offscreen = document.createElement('canvas');
    offscreen.width = 340;
    offscreen.height = 340;
    renderStrokesToCanvas(offscreen, strokesRef.current, null, targetChar, 'blank', false);
    const dataUrl = offscreen.toDataURL('image/png');
    onSubmit(strokesRef.current, dataUrl);
  };

  const modeBadge = getHandwritingGuideBadge(guideMode);

  return (
    <div className="fuwa-kid-noselect flex flex-col items-center gap-3 w-full">
      <div className="flex items-center justify-between w-full max-w-[340px] text-xs sm:text-sm font-bold text-slate-600">
        <span className="px-3 py-1 rounded-full bg-pink-100 text-pink-700">{modeBadge}</span>
        <span>
          かいたせん: {strokeCount}
          {expectedStrokes ? ` / めやす ${expectedStrokes}かく` : ''}
        </span>
      </div>

      <div className="relative rounded-3xl overflow-hidden border-4 border-pink-300 shadow-2xl bg-white">
        <canvas
          ref={canvasRef}
          width={340}
          height={340}
          onPointerDown={handlePointerDown}
          onPointerMove={handlePointerMove}
          onPointerUp={finishActiveStroke}
          onPointerCancel={finishActiveStroke}
          className="w-[300px] h-[300px] sm:w-[340px] sm:h-[340px] touch-none cursor-crosshair block"
        />
      </div>

      {feedback && (
        <div className="px-4 py-2 rounded-2xl bg-amber-50 border-2 border-amber-200 text-amber-900 font-bold text-sm text-center max-w-sm">
          {feedback}
        </div>
      )}

      <div className="flex items-center gap-3 w-full max-w-[340px]">
        <button
          type="button"
          onClick={handleClear}
          className="fuwa-btn flex-1 py-3 rounded-2xl bg-white border-2 border-slate-200 text-slate-700 font-extrabold text-base shadow-sm cursor-pointer"
        >
          🧹 けす
        </button>
        <button
          type="button"
          disabled={submitting || strokeCount === 0}
          onClick={handleDone}
          className="fuwa-btn flex-[2] py-3.5 rounded-2xl bg-gradient-to-r from-pink-500 via-fuchsia-500 to-purple-500 text-white font-extrabold text-lg shadow-lg disabled:opacity-40 cursor-pointer"
        >
          {submitting ? '✨ みているよ…' : '✨ できた！'}
        </button>
      </div>
    </div>
  );
}
